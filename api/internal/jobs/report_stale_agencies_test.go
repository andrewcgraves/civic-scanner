package jobs

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

var (
	staleReportNow = time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC)
	staleAgencies  = []store.StaleAgency{
		{Slug: "la-metro", Name: "LA Metro", LastCheckedAt: time.Date(2026, 12, 6, 13, 0, 0, 0, time.UTC)},
		{Slug: "octa", Name: "OCTA", LastCheckedAt: time.Date(2026, 12, 7, 5, 4, 0, 0, time.FixedZone("PST", -8*60*60))},
	}
)

type fakeStaleAgencies struct {
	stale  []store.StaleAgency
	err    error
	asked  int
	slugs  []string
	before time.Time
}

func (f *fakeStaleAgencies) ListStaleAgencies(_ context.Context, slugs []string, before time.Time) ([]store.StaleAgency, error) {
	f.asked++
	f.slugs, f.before = slugs, before
	return f.stale, f.err
}

type staleReportFixture struct {
	worker  *ReportStaleAgenciesWorker
	store   *fakeStaleAgencies
	alerter *recordingAlerter
	logs    *strings.Builder
}

func newStaleReportFixture(stale []store.StaleAgency) *staleReportFixture {
	f := &staleReportFixture{store: &fakeStaleAgencies{stale: stale}, alerter: &recordingAlerter{}, logs: &strings.Builder{}}
	f.worker = &ReportStaleAgenciesWorker{
		logger: slog.New(slog.NewJSONHandler(f.logs, nil)),
		store:  f.store,
		registry: sources.NewRegistry(sources.Deps{}, map[string]sources.Constructor{
			"octa":     sourcestest.Constructor(sourcestest.Returning()),
			"la-metro": sourcestest.Constructor(sourcestest.Returning()),
		}),
		clock:   sourcestest.NewClock(staleReportNow),
		enabled: flag(true),
		alerter: f.alerter,
	}
	return f
}

func (f *staleReportFixture) work(t *testing.T) error {
	t.Helper()
	return f.worker.Work(t.Context(), &river.Job[ReportStaleAgenciesArgs]{JobRow: &rivertype.JobRow{ID: 9}})
}

func (f *staleReportFixture) errorLines() int {
	return strings.Count(f.logs.String(), `"level":"ERROR"`)
}

func TestReportStaleAgenciesArgs(t *testing.T) {
	args := ReportStaleAgenciesArgs{}
	if kind := args.Kind(); kind != "report_stale_agencies" {
		t.Errorf("Kind() = %q", kind)
	}
	opts := args.InsertOpts()
	if opts.MaxAttempts != 5 || !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue {
		t.Errorf("InsertOpts() = %+v", opts)
	}
}

func TestPeriodicStaleAgencyReportRunsTwoHoursAfterTheChecks(t *testing.T) {
	cases := map[string]struct {
		checkHour int
		now       time.Time
		slot      time.Time
	}{
		"early by a few ms":         {13, time.Date(2026, 12, 27, 14, 59, 59, 950_000_000, time.UTC), time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC)},
		"later that day":            {13, time.Date(2026, 12, 27, 23, 0, 0, 0, time.UTC), time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC)},
		"before the hour":           {13, time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC), time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)},
		"at midnight":               {22, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)},
		"past midnight":             {23, time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)},
		"midnight, before the hour": {23, time.Date(2026, 12, 28, 0, 30, 0, 0, time.UTC), time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			args, opts := periodicStaleAgencyReport(staleAgencyReportSchedule(tc.checkHour), sourcestest.NewClock(tc.now), "ingest")()
			if want := (ReportStaleAgenciesArgs{Slot: tc.slot}); args != want || opts.Queue != "ingest" {
				t.Errorf("args = %+v, opts = %+v, want %+v on ingest", args, opts, want)
			}
		})
	}
}

func TestReportStaleAgenciesSendsOneAlertForAllOfThem(t *testing.T) {
	f := newStaleReportFixture(staleAgencies)
	if err := f.work(t); err != nil {
		t.Fatalf("Work: %v", err)
	}

	want := []Alert{{
		Text:      "No successful agency check for over 48 hours: LA Metro (none since 2026-12-06 13:00 UTC), OCTA (none since 2026-12-07 13:04 UTC)",
		Metric:    "stale_agency_checks",
		Value:     "la-metro,octa",
		Threshold: "48h0m0s",
	}}
	if got := f.alerter.sent(); !slices.Equal(got, want) {
		t.Errorf("alerts = %+v, want %+v", got, want)
	}
	logs := f.logs.String()
	if f.errorLines() != 1 || !strings.Contains(logs, `"level":"ERROR","msg":"stale agency checks alert"`) || !strings.Contains(logs, want[0].Text) {
		t.Errorf("logs = %s, want one error line with the alert text", logs)
	}
}

func TestReportStaleAgenciesAsksForAdaptedAgenciesUncheckedForTwoDays(t *testing.T) {
	f := newStaleReportFixture(nil)
	if err := f.work(t); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if want := []string{"la-metro", "octa"}; !slices.Equal(f.store.slugs, want) {
		t.Errorf("slugs = %v, want %v", f.store.slugs, want)
	}
	if want := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC); !f.store.before.Equal(want) {
		t.Errorf("cutoff = %s, want %s", f.store.before, want)
	}
}

func TestReportStaleAgenciesStaysQuietWhenNoneIsStale(t *testing.T) {
	f := newStaleReportFixture(nil)
	if err := f.work(t); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if n := len(f.alerter.sent()); n != 0 || f.errorLines() != 0 {
		t.Errorf("alerts = %d, logs = %s, want neither an alert nor an error", n, f.logs)
	}
}

func TestReportStaleAgenciesWithTheFlagOffReportsNothing(t *testing.T) {
	f := newStaleReportFixture(staleAgencies)
	f.worker.enabled = flag(false)
	if err := f.work(t); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if n := len(f.alerter.sent()); n != 0 || f.errorLines() != 0 || f.store.asked != 0 {
		t.Errorf("flag off: alerts = %d, queries = %d, logs = %s", n, f.store.asked, f.logs)
	}
}

func TestReportStaleAgenciesReturnsAFailedPostForRetry(t *testing.T) {
	f := newStaleReportFixture(staleAgencies)
	f.alerter.err = errors.New("alert: status 500")
	if err := f.work(t); !errors.Is(err, f.alerter.err) {
		t.Errorf("Work = %v, want %v", err, f.alerter.err)
	}
	if f.errorLines() != 1 {
		t.Errorf("logs = %s, want the alert logged although the post failed", f.logs)
	}
}

func TestReportStaleAgenciesWithoutAlerterOnlyLogs(t *testing.T) {
	f := newStaleReportFixture(staleAgencies)
	f.worker.alerter = nil
	if err := f.work(t); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if !strings.Contains(f.logs.String(), `"msg":"stale agency checks alert"`) {
		t.Errorf("logs = %s, want the alert logged", f.logs)
	}
}

func TestReportStaleAgenciesReturnsAStoreFailureForRetry(t *testing.T) {
	f := newStaleReportFixture(nil)
	f.store.err = errors.New("database down")
	if err := f.work(t); !errors.Is(err, f.store.err) {
		t.Errorf("Work = %v, want %v", err, f.store.err)
	}
}
