package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/entitlement"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

const (
	WebhookQueue          = "webhooks"
	webhookQueueWorkers   = 10
	webhookSweepInterval  = time.Minute
	webhookSweepLimit     = 100
	webhookSweepLookback  = 1000
	webhookFanOutAttempts = 5
	webhookDeliverTimeout = webhooks.DefaultRequestTimeout + 15*time.Second
)

type Webhooks struct {
	Sealer       *webhooks.Sealer
	Sender       webhooks.WebhookSender
	Addresses    webhooks.AddressCheck
	PublicWebURL string
}

type EnqueueWebhookFanOutsArgs struct {
	Slot time.Time `json:"slot"`
}

func (EnqueueWebhookFanOutsArgs) Kind() string { return "enqueue_webhook_fan_outs" }

func (EnqueueWebhookFanOutsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 1,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByQueue: true},
	}
}

type webhookSweepStore interface {
	ListEventsAwaitingFanOut(ctx context.Context, p store.FanOutParams) ([]store.EventID, error)
}

type EnqueueWebhookFanOutsWorker struct {
	river.WorkerDefaults[EnqueueWebhookFanOutsArgs]

	logger   *slog.Logger
	store    webhookSweepStore
	delivery *webhooks.Delivery
	queue    string
}

func (w *EnqueueWebhookFanOutsWorker) Work(ctx context.Context, job *river.Job[EnqueueWebhookFanOutsArgs]) error {
	logger := w.logger.With("job_id", job.ID, "slot", job.Args.Slot)
	if !w.delivery.Configured() {
		logger.DebugContext(ctx, "webhook events not swept: WEBHOOK_SECRET_KEY is not configured")
		return nil
	}
	ids, err := w.store.ListEventsAwaitingFanOut(ctx, store.FanOutParams{Limit: webhookSweepLimit, Lookback: webhookSweepLookback})
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		logger.DebugContext(ctx, "webhook events swept: none waiting")
		return nil
	}
	client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return err
	}
	params := make([]river.InsertManyParams, 0, len(ids))
	for _, id := range ids {
		params = append(params, river.InsertManyParams{
			Args:       FanOutWebhooksArgs{EventID: id},
			InsertOpts: &river.InsertOpts{Queue: w.queue},
		})
	}
	results, err := client.InsertMany(ctx, params)
	if err != nil {
		return fmt.Errorf("enqueue webhook fan-outs: %w", err)
	}
	skipped := 0
	for _, r := range results {
		if r.UniqueSkippedAsDuplicate {
			skipped++
		}
	}
	logger.InfoContext(ctx, "webhook events swept", "waiting", len(ids), "inserted", len(results)-skipped, "duplicates", skipped,
		"limit", webhookSweepLimit)
	return nil
}

func periodicWebhookSweep(clock clock.Clock, queue string) river.PeriodicJobConstructor {
	return func() (river.JobArgs, *river.InsertOpts) {
		return EnqueueWebhookFanOutsArgs{Slot: clock.Now().UTC().Truncate(webhookSweepInterval)}, &river.InsertOpts{Queue: queue}
	}
}

type FanOutWebhooksArgs struct {
	EventID store.EventID `json:"event_id"`
}

func (FanOutWebhooksArgs) Kind() string { return "fan_out_webhooks" }

func (FanOutWebhooksArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: webhookFanOutAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByQueue: true},
	}
}

type webhookFanOutStore interface {
	WebhookFanOutTargets(ctx context.Context, eventID store.EventID) (store.WebhookFanOut, error)
	ClaimWebhookFanOutTx(ctx context.Context, tx pgx.Tx, eventID store.EventID, sequence int64, deliveries int) (bool, error)
}

type FanOutWebhooksWorker struct {
	river.WorkerDefaults[FanOutWebhooksArgs]

	logger       *slog.Logger
	pool         *pgxpool.Pool
	store        webhookFanOutStore
	enabled      featureflags.Func
	deliverQueue string
	promptQueue  string
}

func (w *FanOutWebhooksWorker) Work(ctx context.Context, job *river.Job[FanOutWebhooksArgs]) error {
	logger := w.logger.With("job_id", job.ID, "event_id", job.Args.EventID)
	fo, err := w.store.WebhookFanOutTargets(ctx, job.Args.EventID)
	if errors.Is(err, store.ErrNotFound) {
		return river.JobCancel(fmt.Errorf("fan out webhooks: event %s: %w", job.Args.EventID, err))
	}
	if err != nil {
		return err
	}
	decided := make(map[string]entitlement.Decision)
	var targets []store.WebhookTarget
	for _, t := range fo.Targets {
		entitled, seen := decided[t.WorkOSUserID]
		if !seen {
			entitled = entitlement.Decide(ctx, w.enabled, entitlement.Subject{WorkOSUserID: t.WorkOSUserID, Plan: t.Plan})
			decided[t.WorkOSUserID] = entitled
		}
		if entitled.Webhooks.Allowed() {
			t.Directed = t.Directed && entitled.Directed.Allowed()
			targets = append(targets, t)
		}
	}
	prompts := 0
	claimed := false
	err = pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		var err error
		if claimed, err = w.store.ClaimWebhookFanOutTx(ctx, tx, fo.EventID, fo.Sequence, len(targets)); err != nil || !claimed || len(targets) == 0 {
			return err
		}
		client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
		if err != nil {
			return err
		}
		params := make([]river.InsertManyParams, 0, len(targets))
		for _, t := range targets {
			if t.Directed {
				prompts++
				params = append(params, river.InsertManyParams{
					Args:       RunDirectedPromptsArgs{SubscriptionID: t.SubscriptionID, EventID: fo.EventID},
					InsertOpts: &river.InsertOpts{Queue: w.promptQueue},
				})
				continue
			}
			params = append(params, river.InsertManyParams{
				Args:       DeliverWebhookArgs{SubscriptionID: t.SubscriptionID, EventID: fo.EventID},
				InsertOpts: &river.InsertOpts{Queue: w.deliverQueue},
			})
		}
		if _, err := client.InsertManyTx(ctx, tx, params); err != nil {
			return fmt.Errorf("enqueue webhook deliveries: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !claimed {
		logger.InfoContext(ctx, "webhook event already fanned out")
		return nil
	}
	logger.InfoContext(ctx, "webhook event fanned out", "subscriptions", len(fo.Targets), "deliveries", len(targets), "directed_prompts", prompts)
	return nil
}

type DeliverWebhookArgs struct {
	SubscriptionID store.WebhookSubscriptionID `json:"subscription_id"`
	EventID        store.EventID               `json:"event_id"`
}

func (DeliverWebhookArgs) Kind() string { return "deliver_webhook" }

func (DeliverWebhookArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       WebhookQueue,
		MaxAttempts: webhooks.MaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByQueue: true},
	}
}

type DeliverWebhookWorker struct {
	river.WorkerDefaults[DeliverWebhookArgs]

	delivery *webhooks.Delivery
	clock    clock.Clock
}

func (w *DeliverWebhookWorker) Timeout(*river.Job[DeliverWebhookArgs]) time.Duration {
	return webhookDeliverTimeout
}

func (w *DeliverWebhookWorker) NextRetry(job *river.Job[DeliverWebhookArgs]) time.Time {
	return w.clock.Now().Add(webhooks.RetryDelay(len(job.Errors)+1, rand.Float64())) //nolint:gosec
}

func (w *DeliverWebhookWorker) Work(ctx context.Context, job *river.Job[DeliverWebhookArgs]) error {
	return riverResult(w.delivery.Deliver(ctx, webhooks.Attempt{
		SubscriptionID: job.Args.SubscriptionID,
		EventID:        job.Args.EventID,
		Number:         job.Attempt,
		Final:          job.Attempt >= job.MaxAttempts,
	}))
}

type DeliverWebhookTestArgs struct {
	TestID uuid.UUID `json:"test_id"`
}

func (DeliverWebhookTestArgs) Kind() string { return "deliver_webhook_test" }

func (DeliverWebhookTestArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: WebhookQueue, MaxAttempts: 1}
}

type EnqueueWebhookTest struct {
	Client Inserter
	Queue  string
}

func (e EnqueueWebhookTest) WebhookTestQueued(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	queue := e.Queue
	if queue == "" {
		queue = WebhookQueue
	}
	if _, err := e.Client.InsertTx(ctx, tx, DeliverWebhookTestArgs{TestID: id}, &river.InsertOpts{Queue: queue}); err != nil {
		return fmt.Errorf("enqueue webhook test: %w", err)
	}
	return nil
}

type DeliverWebhookTestWorker struct {
	river.WorkerDefaults[DeliverWebhookTestArgs]

	logger   *slog.Logger
	delivery *webhooks.Delivery
}

func (w *DeliverWebhookTestWorker) Timeout(*river.Job[DeliverWebhookTestArgs]) time.Duration {
	return webhookDeliverTimeout
}

func (w *DeliverWebhookTestWorker) Work(ctx context.Context, job *river.Job[DeliverWebhookTestArgs]) error {
	_, err := w.delivery.Test(ctx, job.Args.TestID)
	if errors.Is(err, store.ErrNotFound) {
		w.logger.InfoContext(ctx, "webhook test not sent", "reason", string(webhooks.SubscriptionGone), "job_id", job.ID, "test_id", job.Args.TestID)
		return nil
	}
	if err != nil {
		return river.JobCancel(fmt.Errorf("webhook test %s: %w", job.Args.TestID, err))
	}
	return nil
}

func riverResult(o webhooks.Outcome) error {
	switch o.Kind {
	case webhooks.Retryable:
		return o.Err
	case webhooks.Final:
		return river.JobCancel(o.Err)
	case webhooks.Postponed:
		return river.JobSnooze(o.Wait)
	case webhooks.Sent, webhooks.Skipped:
	}
	return nil
}
