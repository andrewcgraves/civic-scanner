package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/extract"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/llm"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

func agendaJob() *river.Job[ProcessAgendaArgs] {
	return &river.Job[ProcessAgendaArgs]{
		JobRow: &rivertype.JobRow{ID: 3},
		Args:   ProcessAgendaArgs{MeetingID: uuid.New(), AgendaURL: "https://agency.test/agenda.pdf"},
	}
}

type latestAgenda struct {
	version store.AgendaVersion
	err     error
}

func (l latestAgenda) LatestAgendaVersion(context.Context, uuid.UUID) (store.AgendaVersion, error) {
	return l.version, l.err
}

func (latestAgenda) AddAgendaVersionTx(context.Context, pgx.Tx, store.AgendaVersionInput) (store.AgendaVersion, bool, error) {
	return store.AgendaVersion{}, false, errors.New("latestAgenda stores no versions")
}

func agendaWorker(fetcher fetch.Fetcher) *ProcessAgendaWorker {
	return &ProcessAgendaWorker{
		logger:    discard,
		store:     latestAgenda{err: store.ErrNotFound},
		enabled:   flag(true),
		fetcher:   fetcher,
		extractor: &extract.Extractor{PDF: extract.InProcess{}},
	}
}

func isCancel(err error) bool {
	var cancel *river.JobCancelError
	return errors.As(err, &cancel)
}

func TestProcessAgendaArgs(t *testing.T) {
	args := ProcessAgendaArgs{}
	if kind := args.Kind(); kind != "process_agenda" {
		t.Errorf("Kind() = %q, want process_agenda", kind)
	}
	opts := args.InsertOpts()
	if opts.MaxAttempts != 5 || !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue || opts.UniqueOpts.ByPeriod != 24*time.Hour {
		t.Errorf("InsertOpts() = %+v", opts)
	}
}

func TestProcessAgendaTimeout(t *testing.T) {
	if got := (&ProcessAgendaWorker{}).Timeout(agendaJob()); got != 5*time.Minute {
		t.Errorf("Timeout = %v, want 5m", got)
	}
}

func TestProcessAgendaWithFlagOffNeverFetches(t *testing.T) {
	fake := fetchtest.Returning("<p>agenda</p>")
	w := &ProcessAgendaWorker{logger: discard, enabled: flag(false), fetcher: fake}
	if err := w.Work(t.Context(), agendaJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if calls := fake.Calls(); len(calls) != 0 {
		t.Errorf("fetched %d times with the flag off", len(calls))
	}
}

func TestProcessAgendaWithoutFetcherIsCancelled(t *testing.T) {
	w := &ProcessAgendaWorker{logger: discard, enabled: flag(true)}
	err := w.Work(t.Context(), agendaJob())
	if !isCancel(err) || !errors.Is(err, ErrNoFetcher) {
		t.Errorf("Work = %v, want a cancelled ErrNoFetcher", err)
	}
}

func TestProcessAgendaFetchesTheAgendaURL(t *testing.T) {
	fake := fetchtest.Failing(&fetch.Error{StatusCode: 404, Err: errors.New("gone")})
	w := agendaWorker(fake)
	job := agendaJob()
	_ = w.Work(t.Context(), job)
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].URL != job.Args.AgendaURL || calls[0].MaxBytes != 0 {
		t.Errorf("fetch calls = %+v", calls)
	}
}

func TestProcessAgendaSendsTheValidatorsOfTheLatestVersionAtTheSameURL(t *testing.T) {
	job := agendaJob()
	stored := store.AgendaVersion{SourceURL: job.Args.AgendaURL, ETag: `"v1"`, LastModified: "Fri, 20 Nov 2026 08:30:00 GMT"}
	cases := map[string]struct {
		latest latestAgenda
		want   fetch.Validators
	}{
		"same url":       {latestAgenda{version: stored}, fetch.Validators{ETag: `"v1"`, LastModified: "Fri, 20 Nov 2026 08:30:00 GMT"}},
		"moved url":      {latestAgenda{version: store.AgendaVersion{SourceURL: "https://agency.test/old.pdf", ETag: `"v1"`}}, fetch.Validators{}},
		"no version yet": {latestAgenda{err: store.ErrNotFound}, fetch.Validators{}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fake := fetchtest.Failing(&fetch.Error{StatusCode: 404, Err: errors.New("gone")})
			w := agendaWorker(fake)
			w.store = tc.latest
			_ = w.Work(t.Context(), job)
			if calls := fake.Calls(); len(calls) != 1 || calls[0].Validators != tc.want {
				t.Errorf("fetch calls = %+v, want validators %+v", calls, tc.want)
			}
		})
	}
}

func TestProcessAgendaSkipsOnlyAnAgendaTheSourceHasNotRepublished(t *testing.T) {
	published := time.Date(2026, 11, 6, 23, 19, 50, 827_000_000, time.UTC)
	cases := map[string]struct {
		change  func(args *ProcessAgendaArgs, latest *latestAgenda)
		fetches int
	}{
		"not republished": {func(*ProcessAgendaArgs, *latestAgenda) {}, 0},
		"same instant in another location": {func(_ *ProcessAgendaArgs, l *latestAgenda) {
			l.version.SourcePublishedAt = published.In(time.FixedZone("", -8*3600))
		}, 0},
		"manual": {func(a *ProcessAgendaArgs, _ *latestAgenda) { a.Manual = true }, 1},
		"no published time": {func(a *ProcessAgendaArgs, l *latestAgenda) {
			a.AgendaPublishedAt, l.version.SourcePublishedAt = time.Time{}, time.Time{}
		}, 1},
		"moved url":               {func(_ *ProcessAgendaArgs, l *latestAgenda) { l.version.SourceURL = "https://agency.test/old.pdf" }, 1},
		"read directly, etag":     {func(_ *ProcessAgendaArgs, l *latestAgenda) { l.version.ETag = `"v1"` }, 1},
		"read directly, modified": {func(_ *ProcessAgendaArgs, l *latestAgenda) { l.version.LastModified = "Fri, 20 Nov 2026 08:30:00 GMT" }, 1},
		"republished":             {func(a *ProcessAgendaArgs, _ *latestAgenda) { a.AgendaPublishedAt = published.Add(time.Millisecond) }, 1},
		"stored without its time": {func(_ *ProcessAgendaArgs, l *latestAgenda) { l.version.SourcePublishedAt = time.Time{} }, 1},
		"no version yet":          {func(_ *ProcessAgendaArgs, l *latestAgenda) { *l = latestAgenda{err: store.ErrNotFound} }, 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			job := agendaJob()
			job.Args.AgendaPublishedAt = published
			latest := latestAgenda{version: store.AgendaVersion{SourceURL: job.Args.AgendaURL, SourcePublishedAt: published}}
			tc.change(&job.Args, &latest)
			var buf strings.Builder
			fake := fetchtest.Failing(&fetch.Error{StatusCode: 404, Err: errors.New("gone")})
			w := agendaWorker(fake)
			w.logger = slog.New(slog.NewTextHandler(&buf, nil))
			w.store = latest
			err := w.Work(t.Context(), job)
			if calls := fake.Calls(); len(calls) != tc.fetches {
				t.Errorf("fetched %d times, want %d", len(calls), tc.fetches)
			}
			skipped := tc.fetches == 0
			if (err == nil) != skipped {
				t.Errorf("Work = %v, want nil only for a skipped agenda", err)
			}
			if got := strings.Contains(buf.String(), "level=INFO") && strings.Contains(buf.String(), "skipped_unchanged=true"); got != skipped {
				t.Errorf("logged a skip = %v, want %v:\n%s", got, skipped, buf.String())
			}
		})
	}
}

func TestProcessAgendaRetriesWhenTheLatestVersionCannotBeRead(t *testing.T) {
	fake := fetchtest.Returning("<p>agenda</p>")
	w := agendaWorker(fake)
	w.store = latestAgenda{err: context.DeadlineExceeded}
	err := w.Work(t.Context(), agendaJob())
	if isCancel(err) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Work = %v, want a retryable error", err)
	}
	if calls := fake.Calls(); len(calls) != 0 {
		t.Errorf("fetched %d times without the latest version", len(calls))
	}
}

func TestProcessAgendaEndsOnNotModifiedWithoutExtractingOrStoring(t *testing.T) {
	var buf strings.Builder
	w := agendaWorker(&fetchtest.Fake{Respond: func(req fetch.Request) (fetch.Response, error) {
		return fetch.Response{Status: 304, FinalURL: req.URL}, nil
	}})
	w.logger = slog.New(slog.NewTextHandler(&buf, nil))
	w.extractor = &extract.Extractor{PDF: extract.Subprocess{Binary: "/nonexistent/extract"}}
	w.store = latestAgenda{version: store.AgendaVersion{SourceURL: agendaJob().Args.AgendaURL, ETag: `"v1"`}}
	if err := w.Work(t.Context(), agendaJob()); err != nil {
		t.Fatalf("Work = %v, want nil on 304", err)
	}
	if got := buf.String(); !strings.Contains(got, `msg="agenda skipped: not modified"`) || !strings.Contains(got, "skipped_unchanged=true") {
		t.Errorf("log = %q, want the skipped-unchanged line", got)
	}
}

func TestProcessAgendaFallbackSendsNoValidators(t *testing.T) {
	fallback := fetchtest.Failing(&fetch.Error{StatusCode: 404, Err: errors.New("not found")})
	w := agendaWorker(responding("text/html", interstitialPage))
	w.fallback = fallback
	w.store = latestAgenda{version: store.AgendaVersion{SourceURL: agendaJob().Args.AgendaURL, ETag: `"v1"`}}
	_ = w.Work(t.Context(), agendaJob())
	if calls := fallback.Calls(); len(calls) != 1 || !calls[0].Validators.IsZero() {
		t.Errorf("fallback calls = %+v, want one without validators", calls)
	}
}

func TestProcessAgendaRetriesOnlyRetryableFetchErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		cancel bool
	}{
		{"server error", &fetch.Error{StatusCode: 503, Retryable: true, Err: errors.New("unavailable")}, false},
		{"job timeout", context.DeadlineExceeded, false},
		{"not found", &fetch.Error{StatusCode: 404, Err: errors.New("not found")}, true},
		{"too large", &fetch.Error{Err: fetch.ErrTooLarge}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := agendaWorker(fetchtest.Failing(tc.err))
			err := w.Work(t.Context(), agendaJob())
			if isCancel(err) != tc.cancel {
				t.Errorf("Work = %v, cancel = %v", err, tc.cancel)
			}
			if !errors.Is(err, tc.err) {
				t.Errorf("Work = %v does not wrap the cause", err)
			}
		})
	}
}

func TestProcessAgendaCancelsWhenNoTextCanBeExtracted(t *testing.T) {
	cases := map[string]struct {
		resp fetch.Response
		want error
	}{
		"word document": {fetch.Response{Status: 200, ContentType: "application/msword", Body: []byte("\xd0\xcf\x11\xe0")}, extract.ErrUnsupported},
		"broken pdf":    {fetch.Response{Status: 200, ContentType: "application/pdf", Body: []byte("%PDF-1.4\ntruncated")}, extract.ErrMalformed},
		"empty page":    {fetch.Response{Status: 200, ContentType: "text/plain", Body: []byte(" \n ")}, extract.ErrNoText},
		"short page":    {fetch.Response{Status: 200, ContentType: "text/plain", Body: []byte("Agenda to follow.")}, extract.ErrNoText},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fetchtest.Fake{Respond: func(fetch.Request) (fetch.Response, error) { return tc.resp, nil }}
			err := agendaWorker(fake).Work(t.Context(), agendaJob())
			if !isCancel(err) || !errors.Is(err, tc.want) {
				t.Errorf("Work = %v, want a cancelled %v", err, tc.want)
			}
		})
	}
}

func responding(contentType, body string) *fetchtest.Fake {
	return &fetchtest.Fake{Respond: func(req fetch.Request) (fetch.Response, error) {
		return fetch.Response{Status: 200, ContentType: contentType, Body: []byte(body), FinalURL: req.URL}, nil
	}}
}

const interstitialPage = "<html><head><title>Pardon Our Interruption</title></head><body><h1>Pardon Our Interruption</h1></body></html>"

func TestProcessAgendaRetriesABlockedPageWithoutAFallback(t *testing.T) {
	cases := map[string]*ProcessAgendaWorker{
		"no fallback":             agendaWorker(responding("text/html", interstitialPage)),
		"fallback not configured": agendaWorker(responding("text/html", interstitialPage)),
		"fallback is blocked too": agendaWorker(responding("text/html", interstitialPage)),
	}
	cases["fallback not configured"].fallback = fetchtest.Failing(&fetch.Error{Err: fetch.ErrNotConfigured})
	cases["fallback is blocked too"].fallback = responding("text/markdown", "# Pardon Our Interruption")
	for name, w := range cases {
		t.Run(name, func(t *testing.T) {
			err := w.Work(t.Context(), agendaJob())
			if isCancel(err) || !errors.Is(err, extract.ErrBlocked) {
				t.Errorf("Work = %v, want a retryable ErrBlocked", err)
			}
		})
	}
}

func TestProcessAgendaTreatsHTMLForAPDFURLAsBlocked(t *testing.T) {
	page := "<html><body><p>" + strings.Repeat("Our new website has moved this page. ", 10) + "</p></body></html>"
	fallback := fetchtest.Failing(&fetch.Error{StatusCode: 404, Err: errors.New("not found")})
	w := agendaWorker(responding("text/html", page))
	w.fallback = fallback
	err := w.Work(t.Context(), agendaJob())
	var fetchErr *fetch.Error
	if !isCancel(err) || !errors.As(err, &fetchErr) || fetchErr.StatusCode != 404 {
		t.Errorf("Work = %v, want the fallback's permanent 404", err)
	}
	if calls := fallback.Calls(); len(calls) != 1 {
		t.Errorf("fallback calls = %d, want 1", len(calls))
	}
}

func TestProcessAgendaRetriesWhenExtractionIsInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	w := agendaWorker(&fetchtest.Fake{Respond: func(fetch.Request) (fetch.Response, error) {
		cancel()
		return fetch.Response{Status: 200, ContentType: "application/pdf", Body: []byte("%PDF-1.4\n")}, nil
	}})
	w.extractor = &extract.Extractor{PDF: extract.Subprocess{Binary: "/usr/bin/true"}}
	if err := w.Work(ctx, agendaJob()); isCancel(err) || !errors.Is(err, context.Canceled) {
		t.Errorf("Work = %v, want a retryable context.Canceled", err)
	}
}

func TestExpectsPDF(t *testing.T) {
	cases := map[string]bool{
		"https://agency.test/files/Agenda.PDF":                  true,
		"https://agency.test/files/agenda.pdf?version=2":        true,
		"https://metro.legistar.test/View.ashx?M=A&ID=1&GUID=x": false,
		"https://agency.test/agenda.pdf.html":                   false,
		"://bad":                                                false,
	}
	for u, want := range cases {
		if got := expectsPDF(u); got != want {
			t.Errorf("expectsPDF(%q) = %v, want %v", u, got, want)
		}
	}
}

func TestEnqueueProcessAgendaSkipsMeetingsWithoutAgenda(t *testing.T) {
	err := EnqueueProcessAgenda{}.MeetingUpserted(t.Context(), nil, UpsertedMeeting{Meeting: store.Meeting{ID: uuid.New()}})
	if err != nil {
		t.Errorf("MeetingUpserted without agenda = %v", err)
	}
}

func TestEnqueueProcessAgendaNeedsARiverClient(t *testing.T) {
	err := EnqueueProcessAgenda{}.MeetingUpserted(t.Context(), nil, UpsertedMeeting{AgendaURL: "https://agency.test/a.pdf"})
	if err == nil {
		t.Error("MeetingUpserted outside a River job returned no error")
	}
}

func TestNoAgendaFollowUpDoesNothing(t *testing.T) {
	if err := (NoAgendaFollowUp{}).AgendaVersionAdded(t.Context(), nil, store.AgendaVersion{}); err != nil {
		t.Errorf("AgendaVersionAdded = %v", err)
	}
	if err := (NoFollowUp{}).MeetingUpserted(t.Context(), nil, UpsertedMeeting{}); err != nil {
		t.Errorf("MeetingUpserted = %v", err)
	}
}

func TestConfigDefaultsEnqueueAgendasOnTheConfiguredQueue(t *testing.T) {
	st := store.New(nil)
	registry := sources.NewRegistry(sources.Deps{}, nil)
	cfg := Config{Queue: "ingest", Registry: registry}.withDefaults(discard, st)
	followUps, ok := cfg.FollowUp.(FollowUps)
	if !ok || len(followUps) != 3 {
		t.Fatalf("FollowUp = %#v, want three follow-ups", cfg.FollowUp)
	}
	if got, ok := followUps[0].(EnqueueProcessAgenda); !ok || got.Queue != "ingest" {
		t.Errorf("FollowUp[0] = %#v, want EnqueueProcessAgenda on ingest", followUps[0])
	}
	if got, ok := followUps[1].(EnqueueDownloadAudio); !ok || got.Queue != AudioQueue || got.Store != st || got.Enabled == nil {
		t.Errorf("FollowUp[1] = %#v, want EnqueueDownloadAudio on the audio queue", followUps[1])
	}
	if got, ok := followUps[2].(EnqueueSaveBoardRoster); !ok || got.Queue != "ingest" || got.Registry != registry || got.Clock == nil {
		t.Errorf("FollowUp[2] = %#v, want EnqueueSaveBoardRoster on ingest", followUps[2])
	}
	if cfg.AudioTimeout != time.Hour {
		t.Errorf("AudioTimeout = %v", cfg.AudioTimeout)
	}
	if got, ok := cfg.AudioFollowUp.(EnqueueTranscribeAudio); !ok || got.Queue != AudioQueue || got.Enabled == nil || got.Logger != discard {
		t.Errorf("AudioFollowUp = %#v, want EnqueueTranscribeAudio on the audio queue", cfg.AudioFollowUp)
	}
	if _, ok := cfg.Extractor.(*extract.Extractor); !ok {
		t.Errorf("Extractor = %#v", cfg.Extractor)
	}
	if got, ok := cfg.AgendaFollowUp.(EnqueueSummarizeAgenda); !ok || got.Queue != "ingest" || got.Logger != discard {
		t.Errorf("AgendaFollowUp = %#v, want EnqueueSummarizeAgenda on ingest", cfg.AgendaFollowUp)
	}
	if cfg.SummaryTier != llm.TierRoutine || cfg.LLMTimeout != 2*time.Minute {
		t.Errorf("SummaryTier = %q, LLMTimeout = %v, want routine and 2m", cfg.SummaryTier, cfg.LLMTimeout)
	}
	if got := (Config{}).withDefaults(discard, st).FollowUp.(FollowUps)[0].(EnqueueProcessAgenda).Queue; got != river.QueueDefault {
		t.Errorf("default queue = %q", got)
	}
}

func TestLogPDFReportWarnsAboutPartialReads(t *testing.T) {
	cases := []struct {
		name   string
		report *extract.Report
		want   string
	}{
		{"not a pdf", nil, ""},
		{"clean", &extract.Report{Pages: 3, DecodedContentBytes: 10}, `level=INFO msg="agenda pdf read" pages=3 unreadable_pages=0 truncated_pages=0 first_error="" decoded_content_bytes=10 trailing_bytes_cut=0`},
		{"unreadable", &extract.Report{Pages: 3, UnreadablePages: 1, FirstError: "page 2: x"}, `level=WARN msg="agenda pdf read in part" pages=3 unreadable_pages=1 truncated_pages=0 first_error="page 2: x"`},
		{"truncated", &extract.Report{Pages: 3, TruncatedPages: 2}, `level=WARN msg="agenda pdf read in part" pages=3 unreadable_pages=0 truncated_pages=2`},
		{"trailer cut", &extract.Report{Pages: 3, TrailingBytesCut: 40}, `level=WARN msg="agenda pdf read in part" pages=3 unreadable_pages=0 truncated_pages=0 first_error="" decoded_content_bytes=0 trailing_bytes_cut=40`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf strings.Builder
			logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
				if a.Key == slog.TimeKey {
					return slog.Attr{}
				}
				return a
			}}))
			logPDFReport(t.Context(), logger, tc.report)
			if got := buf.String(); !strings.HasPrefix(got, tc.want) || (tc.want == "") != (got == "") {
				t.Errorf("log = %q, want prefix %q", got, tc.want)
			}
		})
	}
}
