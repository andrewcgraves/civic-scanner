package jobs

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

var webhookNow = time.Date(2026, 11, 18, 9, 30, 15, 0, time.UTC)

type fakeSender struct{}

func (fakeSender) Send(context.Context, webhooks.Request) webhooks.Result { return webhooks.Result{} }

func testWebhookSealer(t *testing.T) *webhooks.Sealer {
	t.Helper()
	s, err := webhooks.NewSealer(config.NewSecret(string(bytes.Repeat([]byte{7}, config.WebhookSecretKeyBytes))), config.Secret{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWebhookArgs(t *testing.T) {
	if kind := (DeliverWebhookArgs{}).Kind(); kind != "deliver_webhook" {
		t.Errorf("deliver Kind() = %q", kind)
	}
	if opts := (DeliverWebhookArgs{}).InsertOpts(); opts.MaxAttempts != 8 || opts.Queue != WebhookQueue || !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue {
		t.Errorf("deliver InsertOpts() = %+v", opts)
	}
	if kind := (FanOutWebhooksArgs{}).Kind(); kind != "fan_out_webhooks" {
		t.Errorf("fan-out Kind() = %q", kind)
	}
	if opts := (FanOutWebhooksArgs{}).InsertOpts(); opts.MaxAttempts != 5 || !opts.UniqueOpts.ByArgs {
		t.Errorf("fan-out InsertOpts() = %+v", opts)
	}
	if kind := (EnqueueWebhookFanOutsArgs{}).Kind(); kind != "enqueue_webhook_fan_outs" {
		t.Errorf("sweep Kind() = %q", kind)
	}
	if opts := (EnqueueWebhookFanOutsArgs{}).InsertOpts(); opts.MaxAttempts != 1 || !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue {
		t.Errorf("sweep InsertOpts() = %+v", opts)
	}
	args, opts := periodicWebhookSweep(sourcestest.NewClock(webhookNow), "ingest")()
	if got, ok := args.(EnqueueWebhookFanOutsArgs); !ok || !got.Slot.Equal(time.Date(2026, 11, 18, 9, 30, 0, 0, time.UTC)) || opts.Queue != "ingest" {
		t.Errorf("periodic constructor = %#v, %+v", args, opts)
	}
	if got := (&DeliverWebhookWorker{}).Timeout(nil); got != webhookDeliverTimeout {
		t.Errorf("Timeout = %v", got)
	}
	if kind := (DeliverWebhookTestArgs{}).Kind(); kind != "deliver_webhook_test" {
		t.Errorf("test Kind() = %q", kind)
	}
	if opts := (DeliverWebhookTestArgs{}).InsertOpts(); opts.MaxAttempts != 1 || opts.Queue != WebhookQueue {
		t.Errorf("test InsertOpts() = %+v", opts)
	}
	if got := (&DeliverWebhookTestWorker{}).Timeout(nil); got != webhookDeliverTimeout {
		t.Errorf("test Timeout = %v", got)
	}
}

func TestDeliverWebhookOutcomesBecomeRiverResults(t *testing.T) {
	failure := errors.New("the endpoint answered 503")
	for name, tc := range map[string]struct {
		outcome webhooks.Outcome
		check   func(error) bool
	}{
		"sent":    {webhooks.Outcome{Kind: webhooks.Sent}, func(err error) bool { return err == nil }},
		"skipped": {webhooks.Outcome{Kind: webhooks.Skipped, Reason: webhooks.FreePlan}, func(err error) bool { return err == nil }},
		"retryable": {webhooks.Outcome{Kind: webhooks.Retryable, Err: failure}, func(err error) bool {
			_, cancelled := errors.AsType[*river.JobCancelError](err)
			return errors.Is(err, failure) && !cancelled
		}},
		"final": {webhooks.Outcome{Kind: webhooks.Final, Err: failure}, func(err error) bool {
			cancel, ok := errors.AsType[*river.JobCancelError](err)
			return ok && errors.Is(cancel, failure)
		}},
		"postponed": {webhooks.Outcome{Kind: webhooks.Postponed, Wait: 10 * time.Minute}, func(err error) bool {
			snooze, ok := errors.AsType[*river.JobSnoozeError](err)
			return ok && snooze.Duration == 10*time.Minute
		}},
	} {
		if err := riverResult(tc.outcome); !tc.check(err) {
			t.Errorf("%s: River result %v", name, err)
		}
	}
}

func TestDeliverWebhookNextRetryCountsErrorsNotSnoozes(t *testing.T) {
	w := &DeliverWebhookWorker{clock: sourcestest.NewClock(webhookNow)}
	job := &river.Job[DeliverWebhookArgs]{JobRow: &rivertype.JobRow{Attempt: 5, MaxAttempts: webhooks.MaxAttempts, Errors: []rivertype.AttemptError{{}, {}}}}
	got := w.NextRetry(job).Sub(webhookNow)
	if got < 16*time.Minute*9/10 || got > 16*time.Minute*11/10 {
		t.Errorf("NextRetry after two earlier errors = %v, want about 16m", got)
	}
}

type fakeWebhookSweepStore struct {
	ids   []store.EventID
	err   error
	calls []store.FanOutParams
}

func (s *fakeWebhookSweepStore) ListEventsAwaitingFanOut(_ context.Context, p store.FanOutParams) ([]store.EventID, error) {
	s.calls = append(s.calls, p)
	return s.ids, s.err
}

func TestWebhookSweepNeedsTheSecretKey(t *testing.T) {
	st := &fakeWebhookSweepStore{ids: []store.EventID{{UUID: uuid.New()}}}
	w := &EnqueueWebhookFanOutsWorker{logger: discard, store: st, delivery: &webhooks.Delivery{Sender: fakeSender{}}, queue: "q"}
	if err := w.Work(t.Context(), &river.Job[EnqueueWebhookFanOutsArgs]{JobRow: &rivertype.JobRow{}}); err != nil || len(st.calls) != 0 {
		t.Errorf("Work = %v, calls %d", err, len(st.calls))
	}
}

func TestWebhookSweepAsksForABatch(t *testing.T) {
	st := &fakeWebhookSweepStore{}
	w := &EnqueueWebhookFanOutsWorker{logger: discard, store: st, delivery: &webhooks.Delivery{Sealer: testWebhookSealer(t), Sender: fakeSender{}}, queue: "q"}
	job := &river.Job[EnqueueWebhookFanOutsArgs]{JobRow: &rivertype.JobRow{}}
	if err := w.Work(t.Context(), job); err != nil || len(st.calls) != 1 || st.calls[0] != (store.FanOutParams{Limit: 100, Lookback: 1000}) {
		t.Errorf("Work = %v, calls %+v", err, st.calls)
	}
	st.err = errors.New("db down")
	if err := w.Work(t.Context(), job); err == nil {
		t.Error("a store error is returned")
	}
	st.err, st.ids = nil, []store.EventID{{UUID: uuid.New()}}
	if err := w.Work(t.Context(), job); err == nil {
		t.Error("outside a River client the insert fails")
	}
}
