//go:build integration

package main

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

func resealSealer(t *testing.T, current, previous byte) *webhooks.Sealer {
	t.Helper()
	prev := config.Secret{}
	if previous != 0 {
		prev = config.NewSecret(string(bytes.Repeat([]byte{previous}, config.WebhookSecretKeyBytes)))
	}
	s, err := webhooks.NewSealer(config.NewSecret(string(bytes.Repeat([]byte{current}, config.WebhookSecretKeyBytes))), prev)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func storedWebhookSecret(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) []byte {
	t.Helper()
	sealed, err := store.New(pool).WebhookSubscriptionSecret(t.Context(), store.WebhookSubscriptionID{UUID: id})
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func webhookSubscriptionsWithSecrets(t *testing.T, pool *pgxpool.Pool, secrets map[uuid.UUID][]byte) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	u := signedInUser(t, pool, "reseal_"+uuid.NewString()+"@example.com")
	slug := uniqueName("reseal-agency-")
	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ($1, 'Reseal', 'live', 'https://reseal.example') RETURNING id`, slug).Scan(&agencyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM webhook_subscriptions WHERE agency_id = $1`, agencyID)
		_, _ = pool.Exec(ctx, `DELETE FROM agencies WHERE id = $1`, agencyID)
	})
	for id, sealed := range secrets {
		if _, err := pool.Exec(ctx, `INSERT INTO webhook_subscriptions (id, user_id, agency_id, url, payload_version, secret_ciphertext) VALUES ($1, $2, $3, $4, 'v1', $5)`,
			id, u.ID, agencyID, "https://hooks.example/"+id.String(), sealed); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResealCommandMovesEverySecretToTheCurrentKey(t *testing.T) {
	const previousKey, currentKey = 0x51, 0x52
	t.Setenv("DATABASE_URL", testdb.URL(t))
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("WEBHOOK_SECRET_KEY", encodedWebhookKey(currentKey))
	t.Setenv("WEBHOOK_SECRET_KEY_PREVIOUS", encodedWebhookKey(previousKey))
	pool := testdb.Pool(t)

	underPrevious, underCurrent, broken := uuid.New(), uuid.New(), uuid.New()
	secrets := map[uuid.UUID]config.Secret{underPrevious: webhooks.NewSecret(), underCurrent: webhooks.NewSecret()}
	oldSealed, err := resealSealer(t, previousKey, 0).Seal(store.WebhookSubscriptionID{UUID: underPrevious}, secrets[underPrevious])
	if err != nil {
		t.Fatal(err)
	}
	currentSealed, err := resealSealer(t, currentKey, 0).Seal(store.WebhookSubscriptionID{UUID: underCurrent}, secrets[underCurrent])
	if err != nil {
		t.Fatal(err)
	}
	brokenSealed, err := resealSealer(t, 0x53, 0).Seal(store.WebhookSubscriptionID{UUID: broken}, webhooks.NewSecret())
	if err != nil {
		t.Fatal(err)
	}
	webhookSubscriptionsWithSecrets(t, pool, map[uuid.UUID][]byte{underPrevious: oldSealed, underCurrent: currentSealed, broken: brokenSealed})

	var out strings.Builder
	err = dispatch(t.Context(), []string{resealCommand}, &out, &out)
	if !errors.Is(err, errResealBroken) {
		t.Fatalf("err = %v, want the unreadable error for the subscription sealed under neither key", err)
	}
	if !regexp.MustCompile(`^re-encrypted 1 of \d+ webhook secrets under the current key\n`).MatchString(out.String()) ||
		!strings.Contains(out.String(), "subscription "+broken.String()+": opens under neither key\n") {
		t.Fatalf("output %q", out.String())
	}

	onlyCurrent := resealSealer(t, currentKey, 0)
	for id, secret := range secrets {
		opened, err := onlyCurrent.Open(store.WebhookSubscriptionID{UUID: id}, storedWebhookSecret(t, pool, id))
		if err != nil || opened.Reveal() != secret.Reveal() {
			t.Errorf("subscription %s does not open under the current key alone: %v", id, err)
		}
	}
	if !bytes.Equal(storedWebhookSecret(t, pool, underCurrent), currentSealed) {
		t.Error("a secret already under the current key was rewritten")
	}
	if !bytes.Equal(storedWebhookSecret(t, pool, broken), brokenSealed) {
		t.Error("an unreadable secret was rewritten")
	}

	out.Reset()
	if err := dispatch(t.Context(), []string{resealCommand}, &out, &out); !errors.Is(err, errResealBroken) || !strings.HasPrefix(out.String(), "re-encrypted 0 of ") {
		t.Errorf("second run: err = %v, output %q; want nothing re-encrypted", err, out.String())
	}
}

func TestResealLeavesASecretChangedMeanwhile(t *testing.T) {
	const previousKey, currentKey = 0x61, 0x62
	pool := testdb.Pool(t)
	id := uuid.New()
	oldSealed, err := resealSealer(t, previousKey, 0).Seal(store.WebhookSubscriptionID{UUID: id}, webhooks.NewSecret())
	if err != nil {
		t.Fatal(err)
	}
	webhookSubscriptionsWithSecrets(t, pool, map[uuid.UUID][]byte{id: oldSealed})
	rotatedByOwner, err := resealSealer(t, currentKey, 0).Seal(store.WebhookSubscriptionID{UUID: id}, webhooks.NewSecret())
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	if _, err := pool.Exec(t.Context(), `UPDATE webhook_subscriptions SET secret_ciphertext = $2 WHERE id = $1`, id, rotatedByOwner); err != nil {
		t.Fatal(err)
	}
	resealed, changed, err := resealSealer(t, currentKey, previousKey).Reseal(store.WebhookSubscriptionID{UUID: id}, oldSealed)
	if err != nil || !changed {
		t.Fatalf("Reseal = %v, %v", changed, err)
	}
	if replaced, err := st.ReplaceSealedWebhookSecret(t.Context(), store.WebhookSubscriptionID{UUID: id}, oldSealed, resealed); err != nil || replaced {
		t.Fatalf("ReplaceSealedWebhookSecret over a newer secret = %v, %v; want not replaced", replaced, err)
	}
	if !bytes.Equal(storedWebhookSecret(t, pool, id), rotatedByOwner) {
		t.Error("the owner's newer secret was overwritten")
	}
}
