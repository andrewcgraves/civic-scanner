package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

const resealCommand = "reseal-webhook-secrets"

var (
	errResealUsage  = errors.New("usage: worker " + resealCommand)
	errResealNoKey  = errors.New("WEBHOOK_SECRET_KEY is not set; " + nothingChanged)
	errResealBroken = errors.New("open under neither WEBHOOK_SECRET_KEY nor WEBHOOK_SECRET_KEY_PREVIOUS; those subscriptions cannot deliver until their owners rotate the secret")
)

const resealHelp = `usage: worker reseal-webhook-secrets

Re-encrypts every stored webhook signing secret under WEBHOOK_SECRET_KEY,
prints how many it changed and exits. A secret still encrypted under
WEBHOOK_SECRET_KEY_PREVIOUS is opened with that key and encrypted again under
the current one; the signing secret itself does not change. Running it again
changes nothing. Once it exits 0, WEBHOOK_SECRET_KEY_PREVIOUS can be removed.
It needs DATABASE_URL and WEBHOOK_SECRET_KEY, and never starts the worker.

  -h, --help, help  print this help
`

type resealResult struct {
	total      int
	changed    int
	raced      []store.WebhookSubscriptionID
	unreadable []store.WebhookSubscriptionID
}

func resealWebhookSecrets(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) > 0 {
		if len(args) == 1 && isHelp(args[0]) {
			_, err := io.WriteString(stdout, resealHelp)
			return err
		}
		return errResealUsage
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Webhooks.Problem != "" {
		return fmt.Errorf("%s; %s", cfg.Webhooks.Problem, nothingChanged)
	}
	if !cfg.Webhooks.Configured() {
		return errResealNoKey
	}
	sealer, err := webhooks.NewSealer(cfg.Webhooks.SecretKey, cfg.Webhooks.PreviousKey)
	if err != nil {
		return err
	}
	pool, err := openCommandPool(ctx, cfg.DatabaseURL, nothingChanged)
	if err != nil {
		return err
	}
	defer pool.Close()

	result, err := reseal(ctx, store.New(pool), sealer)
	if err != nil {
		return fmt.Errorf("%w; %d re-encrypted before the error", err, result.changed)
	}
	return reportReseal(stdout, result)
}

func reseal(ctx context.Context, st *store.Store, sealer *webhooks.Sealer) (resealResult, error) {
	secrets, err := st.SealedWebhookSecrets(ctx)
	if err != nil {
		return resealResult{}, err
	}
	result := resealResult{total: len(secrets)}
	for _, s := range secrets {
		resealed, changed, err := sealer.Reseal(s.SubscriptionID, s.Ciphertext)
		switch {
		case errors.Is(err, webhooks.ErrUnreadable):
			result.unreadable = append(result.unreadable, s.SubscriptionID)
			continue
		case err != nil:
			return result, err
		case !changed:
			continue
		}
		replaced, err := st.ReplaceSealedWebhookSecret(ctx, s.SubscriptionID, s.Ciphertext, resealed)
		if err != nil {
			return result, err
		}
		if !replaced {
			result.raced = append(result.raced, s.SubscriptionID)
			continue
		}
		result.changed++
	}
	return result, nil
}

func reportReseal(w io.Writer, r resealResult) error {
	if _, err := fmt.Fprintf(w, "re-encrypted %d of %d webhook secrets under the current key\n", r.changed, r.total); err != nil {
		return err
	}
	for _, id := range r.raced {
		if _, err := fmt.Fprintf(w, "subscription %s: changed or deleted while this ran; run again to check it\n", id); err != nil {
			return err
		}
	}
	for _, id := range r.unreadable {
		if _, err := fmt.Fprintf(w, "subscription %s: opens under neither key\n", id); err != nil {
			return err
		}
	}
	if len(r.unreadable) > 0 {
		return fmt.Errorf("%d webhook secrets %w", len(r.unreadable), errResealBroken)
	}
	if len(r.raced) > 0 {
		return fmt.Errorf("%d webhook secrets changed while this ran; run it again before removing WEBHOOK_SECRET_KEY_PREVIOUS", len(r.raced))
	}
	return nil
}
