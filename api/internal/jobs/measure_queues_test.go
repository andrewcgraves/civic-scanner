package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

var measureNow = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

type fakeQueueHealth struct {
	health []store.QueueHealth
	err    error
	params store.QueueHealthParams
}

func (f *fakeQueueHealth) QueueHealth(_ context.Context, p store.QueueHealthParams) ([]store.QueueHealth, error) {
	f.params = p
	return f.health, f.err
}

type recordingAlerter struct {
	mu     sync.Mutex
	alerts []Alert
	err    error
}

func (r *recordingAlerter) Alert(_ context.Context, a Alert) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.alerts = append(r.alerts, a)
	return r.err
}

func (r *recordingAlerter) sent() []Alert {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Alert(nil), r.alerts...)
}

type measureFixture struct {
	worker  *MeasureQueuesWorker
	store   *fakeQueueHealth
	alerter *recordingAlerter
	clock   *sourcestest.Clock
	logs    *strings.Builder
}

func newMeasureFixture() *measureFixture {
	f := &measureFixture{
		store:   &fakeQueueHealth{},
		alerter: &recordingAlerter{},
		clock:   sourcestest.NewClock(measureNow),
		logs:    &strings.Builder{},
	}
	f.worker = &MeasureQueuesWorker{
		logger: slog.New(slog.NewJSONHandler(f.logs, nil)),
		store:  f.store,
		clock:  f.clock,
		thresholds: map[string]queueThreshold{
			"default": defaultQueueThreshold,
			"audio":   audioQueueThreshold,
		},
		alerter: f.alerter,
	}
	return f
}

func (f *measureFixture) run(t *testing.T) {
	t.Helper()
	job := &river.Job[MeasureQueuesArgs]{JobRow: &rivertype.JobRow{ID: 7}}
	if err := f.worker.Work(t.Context(), job); err != nil {
		t.Fatalf("Work: %v", err)
	}
}

func TestMeasureQueuesArgs(t *testing.T) {
	args := MeasureQueuesArgs{}
	if kind := args.Kind(); kind != "measure_queues" {
		t.Errorf("Kind() = %q", kind)
	}
	opts := args.InsertOpts()
	if !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue || opts.MaxAttempts != checkMaxAttempts {
		t.Errorf("InsertOpts() = %+v", opts)
	}
}

func TestPeriodicQueueMeasureTargetsTheCurrentInterval(t *testing.T) {
	clock := sourcestest.NewClock(time.Date(2026, 12, 22, 12, 14, 59, 0, time.UTC))
	args, opts := periodicQueueMeasure(clock, "ingest")()
	want := MeasureQueuesArgs{Slot: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	if args != want || opts.Queue != "ingest" {
		t.Errorf("args = %+v, opts = %+v", args, opts)
	}
}

func TestQueueThresholdsHaveNamedDefaultsForEveryQueue(t *testing.T) {
	for name, th := range map[string]queueThreshold{"default": defaultQueueThreshold, "audio": audioQueueThreshold, "webhooks": webhookQueueThreshold} {
		if th.oldestAvailable <= 0 || th.discarded <= 0 {
			t.Errorf("%s threshold = %+v, want positive limits", name, th)
		}
	}
}

func TestMeasureQueuesLogsEveryQueueWithoutAlertingUnderTheThresholds(t *testing.T) {
	f := newMeasureFixture()
	f.store.health = []store.QueueHealth{
		{Queue: "audio", OldestAvailable: measureNow.Add(-time.Hour)},
		{Queue: "default"},
	}
	f.run(t)

	if got := f.store.params.Queues; len(got) != 2 || got[0] != "audio" || got[1] != "default" {
		t.Errorf("queues measured = %v, want [audio default]", got)
	}
	if !f.store.params.DiscardedSince.Equal(measureNow.Add(-24 * time.Hour)) {
		t.Errorf("DiscardedSince = %s, want a day before now", f.store.params.DiscardedSince)
	}
	logs := f.logs.String()
	if strings.Count(logs, `"msg":"river queue measured"`) != 2 || !strings.Contains(logs, `"oldest_available_seconds":3600`) {
		t.Errorf("logs = %s, want one measurement per queue", logs)
	}
	if strings.Contains(logs, `"level":"ERROR"`) || len(f.alerter.sent()) != 0 {
		t.Errorf("alerted under the thresholds: logs = %s, alerts = %+v", logs, f.alerter.sent())
	}
}

func TestMeasureQueuesAlertsWhenAThresholdIsCrossed(t *testing.T) {
	f := newMeasureFixture()
	f.store.health = []store.QueueHealth{
		{Queue: "audio", OldestAvailable: measureNow.Add(-7 * time.Hour)},
		{Queue: "default", Discarded: 3},
	}
	f.run(t)

	alerts := f.alerter.sent()
	if len(alerts) != 2 {
		t.Fatalf("alerts = %+v, want 2", alerts)
	}
	if a := alerts[0]; a.Queue != "audio" || a.Metric != metricOldestAvailable || a.Value != "7h0m0s" || a.Threshold != "6h0m0s" || !strings.Contains(a.Text, "audio") {
		t.Errorf("audio alert = %+v", a)
	}
	if a := alerts[1]; a.Queue != "default" || a.Metric != metricDiscarded || a.Value != "3" || a.Threshold != "1" {
		t.Errorf("default alert = %+v", a)
	}
	if n := strings.Count(f.logs.String(), `"level":"ERROR","msg":"river queue alert"`); n != 2 {
		t.Errorf("error-level alert lines = %d, want 2: %s", n, f.logs)
	}
}

func TestMeasureQueuesRepeatsAnAlertAtMostOncePerPeriod(t *testing.T) {
	f := newMeasureFixture()
	f.store.health = []store.QueueHealth{{Queue: "default", Discarded: 2}}

	f.run(t)
	f.clock.Set(measureNow.Add(queueAlertRepeat - time.Minute))
	f.run(t)
	if n := len(f.alerter.sent()); n != 1 {
		t.Fatalf("alerts within the period = %d, want 1", n)
	}

	f.clock.Set(measureNow.Add(queueAlertRepeat))
	f.run(t)
	if n := len(f.alerter.sent()); n != 2 {
		t.Fatalf("alerts after the period = %d, want 2", n)
	}
}

func TestMeasureQueuesAlertsAgainOnceAClearedConditionReturns(t *testing.T) {
	f := newMeasureFixture()
	f.store.health = []store.QueueHealth{{Queue: "default", Discarded: 2}}
	f.run(t)

	f.store.health = []store.QueueHealth{{Queue: "default"}}
	f.clock.Set(measureNow.Add(15 * time.Minute))
	f.run(t)

	f.store.health = []store.QueueHealth{{Queue: "default", Discarded: 1}}
	f.clock.Set(measureNow.Add(30 * time.Minute))
	f.run(t)
	if n := len(f.alerter.sent()); n != 2 {
		t.Errorf("alerts = %d, want 2 after the condition cleared and returned", n)
	}
}

func TestMeasureQueuesLogsAFailedAlertPostAndCompletes(t *testing.T) {
	f := newMeasureFixture()
	f.alerter.err = errors.New("alert: status 500")
	f.store.health = []store.QueueHealth{{Queue: "default", Discarded: 5}}
	f.run(t)
	if !strings.Contains(f.logs.String(), "river queue alert not posted") {
		t.Errorf("logs = %s, want the failed post logged", f.logs)
	}
}

func TestMeasureQueuesWithoutAlerterOnlyLogs(t *testing.T) {
	f := newMeasureFixture()
	f.worker.alerter = nil
	f.store.health = []store.QueueHealth{{Queue: "default", Discarded: 5}}
	f.run(t)
	if !strings.Contains(f.logs.String(), `"msg":"river queue alert"`) {
		t.Errorf("logs = %s, want the alert logged", f.logs)
	}
}

func TestMeasureQueuesReturnsAStoreError(t *testing.T) {
	f := newMeasureFixture()
	f.store.err = errors.New("database down")
	job := &river.Job[MeasureQueuesArgs]{JobRow: &rivertype.JobRow{ID: 7}}
	if err := f.worker.Work(t.Context(), job); err == nil {
		t.Error("Work returned nil on a store error")
	}
}

func TestURLAlerterPostsTheAlertAsJSON(t *testing.T) {
	var method, contentType, body string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		method, contentType = r.Method, r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}))
	t.Cleanup(srv.Close)

	cases := map[string]struct {
		alert Alert
		want  string
	}{
		"queue": {
			Alert{Text: "River queue audio: stuck", Queue: "audio", Metric: metricOldestAvailable, Value: "7h0m0s", Threshold: "6h0m0s"},
			`{"text":"River queue audio: stuck","queue":"audio","metric":"oldest_available_age","value":"7h0m0s","threshold":"6h0m0s"}`,
		},
		"without a queue": {
			Alert{Text: "No successful agency check", Metric: metricStaleAgencyChecks, Value: "la-metro,octa", Threshold: "48h0m0s"},
			`{"text":"No successful agency check","metric":"stale_agency_checks","value":"la-metro,octa","threshold":"48h0m0s"}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := (URLAlerter{URL: srv.URL + "/hook", Client: srv.Client()}).Alert(t.Context(), tc.alert); err != nil {
				t.Fatalf("Alert: %v", err)
			}
			if method != http.MethodPost || contentType != "application/json" || body != tc.want {
				t.Errorf("request = %s %s %s, want %s", method, contentType, body, tc.want)
			}
		})
	}
}

func TestURLAlerterFailsOnANon2xxStatusWithoutRepeatingTheURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	err := URLAlerter{URL: srv.URL + "/secret-token"}.Alert(t.Context(), Alert{})
	if err == nil || !strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Alert = %v, want a 403 error without the URL", err)
	}
}

func TestURLAlerterErrorLeavesOutTheURLPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL + "/secret-token"
	srv.Close()

	err := URLAlerter{URL: url}.Alert(t.Context(), Alert{})
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Alert = %v, want an error without the URL", err)
	}
}

func TestURLAlerterRejectsAnInvalidURLWithoutRepeatingIt(t *testing.T) {
	err := URLAlerter{URL: "http://secret-token\x7f"}.Alert(t.Context(), Alert{})
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Alert = %v, want an error without the URL", err)
	}
}
