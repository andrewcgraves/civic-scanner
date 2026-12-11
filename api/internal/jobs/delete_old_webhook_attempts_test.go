package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

var attemptRetentionNow = time.Date(2027, 5, 20, 11, 0, 0, 0, time.UTC)

type fakeAttemptRetentionStore struct {
	old   int
	err   error
	calls []store.OldWebhookAttemptsParams
}

func (s *fakeAttemptRetentionStore) DeleteOldWebhookAttempts(_ context.Context, p store.OldWebhookAttemptsParams) (int, error) {
	s.calls = append(s.calls, p)
	if s.err != nil {
		return 0, s.err
	}
	n := min(s.old, p.Limit)
	s.old -= n
	return n, nil
}

func attemptRetentionWorker(st *fakeAttemptRetentionStore) *DeleteOldWebhookAttemptsWorker {
	return &DeleteOldWebhookAttemptsWorker{
		logger: discard,
		store:  st,
		clock:  sourcestest.NewClock(attemptRetentionNow),
		enabled: func(_ context.Context, name featureflags.Key) bool {
			return name == featureflags.WebhookAttemptRetention
		},
	}
}

func attemptRetentionJob() *river.Job[DeleteOldWebhookAttemptsArgs] {
	return &river.Job[DeleteOldWebhookAttemptsArgs]{JobRow: &rivertype.JobRow{ID: 12}}
}

func TestDeleteOldWebhookAttemptsArgs(t *testing.T) {
	args := DeleteOldWebhookAttemptsArgs{}
	if kind := args.Kind(); kind != "delete_old_webhook_attempts" {
		t.Errorf("Kind() = %q", kind)
	}
	opts := args.InsertOpts()
	if opts.MaxAttempts != 5 || !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue {
		t.Errorf("InsertOpts() = %+v", opts)
	}
	if got := (&DeleteOldWebhookAttemptsWorker{}).Timeout(attemptRetentionJob()); got != 5*time.Minute {
		t.Errorf("Timeout = %v, want 5m", got)
	}
}

func TestPeriodicWebhookAttemptRetentionTargetsTodaysSlot(t *testing.T) {
	clock := sourcestest.NewClock(time.Date(2027, 5, 20, 10, 59, 59, 0, time.UTC))
	construct := periodicWebhookAttemptRetention(dailySchedule{hourUTC: webhookAttemptRetentionHourUTC}, clock, "ingest")

	args, opts := construct()
	want := DeleteOldWebhookAttemptsArgs{Slot: time.Date(2027, 5, 20, 11, 0, 0, 0, time.UTC)}
	if args != want || opts.Queue != "ingest" {
		t.Errorf("args = %+v, opts = %+v, want %+v on ingest", args, opts, want)
	}
}

func TestDeleteOldWebhookAttemptsWithTheFlagOffDeletesNothing(t *testing.T) {
	st := &fakeAttemptRetentionStore{old: 3}
	w := attemptRetentionWorker(st)
	w.enabled = func(context.Context, featureflags.Key) bool { return false }

	if err := w.Work(t.Context(), attemptRetentionJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if len(st.calls) != 0 || st.old != 3 {
		t.Errorf("flag off: calls %+v, left %d", st.calls, st.old)
	}
}

func TestDeleteOldWebhookAttemptsKeepsThirtyDaysAndSparesRetries(t *testing.T) {
	st := &fakeAttemptRetentionStore{old: 3}

	if err := attemptRetentionWorker(st).Work(t.Context(), attemptRetentionJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	want := store.OldWebhookAttemptsParams{
		Before:    time.Date(2027, 4, 20, 11, 0, 0, 0, time.UTC),
		RetryKind: "deliver_webhook",
		Limit:     1000,
	}
	if len(st.calls) != 1 || st.calls[0] != want {
		t.Errorf("calls = %+v, want one with %+v", st.calls, want)
	}
	if st.old != 0 {
		t.Errorf("%d old deliveries left", st.old)
	}
}

func TestDeleteOldWebhookAttemptsDeletesInBatchesUntilNoneRemain(t *testing.T) {
	st := &fakeAttemptRetentionStore{old: 2500}

	if err := attemptRetentionWorker(st).Work(t.Context(), attemptRetentionJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if len(st.calls) != 3 || st.old != 0 {
		t.Errorf("calls = %d, left = %d; want 3 batches and none left", len(st.calls), st.old)
	}
}

func TestDeleteOldWebhookAttemptsLeavesTheRestForTheNextRun(t *testing.T) {
	st := &fakeAttemptRetentionStore{old: 25_000}

	if err := attemptRetentionWorker(st).Work(t.Context(), attemptRetentionJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if len(st.calls) != 20 || st.old != 5000 {
		t.Errorf("calls = %d, left = %d; want 20 batches and 5000 left", len(st.calls), st.old)
	}
}

func TestDeleteOldWebhookAttemptsReturnsAStoreFailureForRetry(t *testing.T) {
	boom := errors.New("database unavailable")
	st := &fakeAttemptRetentionStore{old: 10, err: boom}

	if err := attemptRetentionWorker(st).Work(t.Context(), attemptRetentionJob()); !errors.Is(err, boom) {
		t.Errorf("Work = %v, want %v", err, boom)
	}
}
