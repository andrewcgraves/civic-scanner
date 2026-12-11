package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	FlagWebhookAttemptRetention       = "webhook-attempt-retention"
	webhookAttemptRetention           = 30 * 24 * time.Hour
	webhookAttemptRetentionHourUTC    = 11
	webhookAttemptRetentionBatchSize  = 1000
	webhookAttemptRetentionMaxBatches = 20
	webhookAttemptRetentionTimeout    = 5 * time.Minute
)

type DeleteOldWebhookAttemptsArgs struct {
	Slot time.Time `json:"slot"`
}

func (DeleteOldWebhookAttemptsArgs) Kind() string { return "delete_old_webhook_attempts" }

func (DeleteOldWebhookAttemptsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: checkMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByQueue: true},
	}
}

type webhookAttemptRetentionStore interface {
	DeleteOldWebhookAttempts(ctx context.Context, p store.OldWebhookAttemptsParams) (int, error)
}

type DeleteOldWebhookAttemptsWorker struct {
	river.WorkerDefaults[DeleteOldWebhookAttemptsArgs]

	logger  *slog.Logger
	store   webhookAttemptRetentionStore
	clock   sources.Clock
	enabled featureflags.Func
}

func (w *DeleteOldWebhookAttemptsWorker) Timeout(*river.Job[DeleteOldWebhookAttemptsArgs]) time.Duration {
	return webhookAttemptRetentionTimeout
}

func (w *DeleteOldWebhookAttemptsWorker) Work(ctx context.Context, job *river.Job[DeleteOldWebhookAttemptsArgs]) error {
	if !w.enabled(ctx, FlagWebhookAttemptRetention) {
		w.logger.InfoContext(ctx, "old webhook attempts not deleted: flag off", "job_id", job.ID, "flag", FlagWebhookAttemptRetention)
		return nil
	}
	before := w.clock.Now().Add(-webhookAttemptRetention)
	logger := w.logger.With("job_id", job.ID, "slot", job.Args.Slot, "before", before)
	params := store.OldWebhookAttemptsParams{
		Before:    before,
		RetryKind: DeliverWebhookArgs{}.Kind(),
		Limit:     webhookAttemptRetentionBatchSize,
	}
	deleted := 0
	for range webhookAttemptRetentionMaxBatches {
		n, err := w.store.DeleteOldWebhookAttempts(ctx, params)
		if err != nil {
			logger.WarnContext(ctx, "old webhook attempts not deleted; River retries the job", "error", err, "deliveries", deleted)
			return err
		}
		deleted += n
		if n < webhookAttemptRetentionBatchSize {
			logger.InfoContext(ctx, "old webhook attempts deleted", "deliveries", deleted)
			return nil
		}
	}
	logger.InfoContext(ctx, "old webhook attempts deleted; more remain for the next run", "deliveries", deleted,
		"limit", webhookAttemptRetentionBatchSize*webhookAttemptRetentionMaxBatches)
	return nil
}

func periodicWebhookAttemptRetention(schedule dailySchedule, clock sources.Clock, queue string) river.PeriodicJobConstructor {
	return func() (river.JobArgs, *river.InsertOpts) {
		return DeleteOldWebhookAttemptsArgs{Slot: schedule.last(clock.Now().Add(scheduleSlack))}, &river.InsertOpts{Queue: queue}
	}
}
