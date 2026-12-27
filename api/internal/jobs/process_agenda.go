package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/agendadiff"
	"github.com/andrewcgraves/civic-scanner/api/internal/extract"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const processAgendaTimeout = 5 * time.Minute

var ErrNoFetcher = errors.New("jobs: no fetcher configured")

type ProcessAgendaArgs struct {
	MeetingID         uuid.UUID `json:"meeting_id"`
	AgendaURL         string    `json:"agenda_url"`
	AgendaPublishedAt time.Time `json:"agenda_published_at,omitzero"`
	Manual            bool      `json:"manual,omitempty"`
}

func (ProcessAgendaArgs) Kind() string { return "process_agenda" }

func (a ProcessAgendaArgs) InsertOpts() river.InsertOpts {
	if a.Manual {
		return river.InsertOpts{MaxAttempts: checkMaxAttempts, UniqueOpts: manualUniqueOpts()}
	}
	return river.InsertOpts{
		MaxAttempts: checkMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByPeriod: 24 * time.Hour, ByQueue: true},
	}
}

type EnqueueProcessAgenda struct {
	Queue string
}

func (e EnqueueProcessAgenda) MeetingUpserted(ctx context.Context, tx pgx.Tx, m UpsertedMeeting) error {
	if m.AgendaURL == "" || m.AgendaSettled {
		return nil
	}
	client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return err
	}
	_, err = client.InsertTx(ctx, tx, ProcessAgendaArgs{
		MeetingID:         m.Meeting.ID,
		AgendaURL:         m.AgendaURL,
		AgendaPublishedAt: m.AgendaPublishedAt,
		Manual:            m.Manual,
	}, &river.InsertOpts{Queue: e.Queue})
	if err != nil {
		return fmt.Errorf("enqueue process agenda: %w", err)
	}
	return nil
}

type AgendaFollowUp interface {
	AgendaVersionAdded(ctx context.Context, tx pgx.Tx, v store.AgendaVersion) error
}

type NoAgendaFollowUp struct{}

func (NoAgendaFollowUp) AgendaVersionAdded(context.Context, pgx.Tx, store.AgendaVersion) error {
	return nil
}

type TextExtractor interface {
	Text(ctx context.Context, req extract.Request) (extract.Result, error)
}

type agendaStore interface {
	LatestAgendaVersion(ctx context.Context, meetingID uuid.UUID) (store.AgendaVersion, error)
	AddAgendaVersionTx(ctx context.Context, tx pgx.Tx, in store.AgendaVersionInput) (store.AgendaVersion, bool, error)
}

type ProcessAgendaWorker struct {
	river.WorkerDefaults[ProcessAgendaArgs]

	logger    *slog.Logger
	pool      *pgxpool.Pool
	store     agendaStore
	fetcher   fetch.Fetcher
	fallback  fetch.Fetcher
	extractor TextExtractor
	enabled   featureflags.Func
	followUp  AgendaFollowUp
	queue     string
}

func (w *ProcessAgendaWorker) Timeout(*river.Job[ProcessAgendaArgs]) time.Duration {
	return processAgendaTimeout
}

func (w *ProcessAgendaWorker) Work(ctx context.Context, job *river.Job[ProcessAgendaArgs]) error {
	args := job.Args
	logger := w.logger.With("meeting_id", args.MeetingID, "agenda_url", args.AgendaURL, "job_id", job.ID, "trigger", trigger(args.Manual))
	if !w.enabled(ctx, featureflags.CheckAgencies) {
		logger.InfoContext(ctx, "process agenda skipped: flag off", "flag", featureflags.CheckAgencies)
		return nil
	}
	if w.fetcher == nil {
		return river.JobCancel(ErrNoFetcher)
	}

	latest, err := w.latestVersionAtURL(ctx, args)
	if err != nil {
		return err
	}
	validators := fetch.Validators{ETag: latest.ETag, LastModified: latest.LastModified}
	if !args.Manual && validators.IsZero() && !args.AgendaPublishedAt.IsZero() && latest.SourcePublishedAt.Equal(args.AgendaPublishedAt) {
		logger.InfoContext(ctx, "agenda skipped: not republished", "skipped_unchanged", true, "agenda_published_at", args.AgendaPublishedAt)
		return nil
	}
	text, resp, err := w.read(ctx, logger, w.fetcher, fetch.Request{URL: args.AgendaURL, Validators: validators})
	if errors.Is(err, extract.ErrBlocked) && w.fallback != nil {
		logger.WarnContext(ctx, "agenda blocked, trying the fallback fetcher", "error", err)
		var fallbackErr error
		text, resp, fallbackErr = w.read(ctx, logger, w.fallback, fetch.Request{URL: args.AgendaURL})
		if !errors.Is(fallbackErr, fetch.ErrNotConfigured) {
			err = fallbackErr
		}
	}
	if err != nil {
		return agendaError(args.AgendaURL, err)
	}
	if resp.NotModified() {
		logger.InfoContext(ctx, "agenda skipped: not modified", "skipped_unchanged", true)
		return nil
	}

	detectChanges := w.enabled(ctx, featureflags.AgendaChanges)
	hash := store.HashContent(text)
	version, created, err := w.addVersion(ctx, args, text, hash, resp.Validators, detectChanges)
	if errors.Is(err, store.ErrNotFound) {
		return river.JobCancel(err)
	}
	if err != nil {
		return err
	}
	if version.MovedFromURL != "" {
		logger.InfoContext(ctx, "agenda source url moved", "source_url_moved", true, "version", version.Version,
			"previous_source_url", version.MovedFromURL)
	}
	logger.InfoContext(ctx, "agenda processed", "version", version.Version, "created", created,
		"formatting_only", version.RefreshedInPlace, "source_url_moved", version.MovedFromURL != "", "change_event_pending", created && version.ChangeEventPending,
		"content_type", resp.ContentType, "bytes", len(resp.Body), "characters", len(text))
	return nil
}

func (w *ProcessAgendaWorker) latestVersionAtURL(ctx context.Context, args ProcessAgendaArgs) (store.AgendaVersion, error) {
	latest, err := w.store.LatestAgendaVersion(ctx, args.MeetingID)
	if errors.Is(err, store.ErrNotFound) {
		return store.AgendaVersion{}, nil
	}
	if err != nil {
		return store.AgendaVersion{}, err
	}
	if latest.SourceURL != args.AgendaURL {
		return store.AgendaVersion{}, nil
	}
	return latest, nil
}

func (w *ProcessAgendaWorker) read(ctx context.Context, logger *slog.Logger, fetcher fetch.Fetcher, req fetch.Request) (string, fetch.Response, error) {
	resp, err := fetcher.Fetch(ctx, req)
	if err != nil {
		return "", resp, fmt.Errorf("fetch agenda: %w", err)
	}
	if resp.NotModified() {
		return "", resp, nil
	}
	result, err := w.extractor.Text(ctx, extract.Request{ContentType: resp.ContentType, Body: resp.Body, ExpectPDF: expectsPDF(req.URL)})
	if err != nil {
		logger.InfoContext(ctx, "agenda text not extracted", "content_type", resp.ContentType, "bytes", len(resp.Body), "error", err)
		return "", resp, fmt.Errorf("extract agenda: %w", err)
	}
	logPDFReport(ctx, logger, result.PDF)
	return result.Text, resp, nil
}

func logPDFReport(ctx context.Context, logger *slog.Logger, report *extract.Report) {
	if report == nil {
		return
	}
	level, msg := slog.LevelInfo, "agenda pdf read"
	if report.Partial() {
		level, msg = slog.LevelWarn, "agenda pdf read in part"
	}
	logger.Log(ctx, level, msg,
		"pages", report.Pages,
		"unreadable_pages", report.UnreadablePages,
		"truncated_pages", report.TruncatedPages,
		"first_error", report.FirstError,
		"decoded_content_bytes", report.DecodedContentBytes,
		"trailing_bytes_cut", report.TrailingBytesCut)
}

func expectsPDF(agendaURL string) bool {
	u, err := url.Parse(agendaURL)
	return err == nil && strings.HasSuffix(strings.ToLower(u.Path), ".pdf")
}

func (w *ProcessAgendaWorker) addVersion(ctx context.Context, args ProcessAgendaArgs, text string, hash store.ContentHash, validators fetch.Validators, detectChanges bool) (store.AgendaVersion, bool, error) {
	var (
		version store.AgendaVersion
		created bool
	)
	in := store.AgendaVersionInput{
		MeetingID:         args.MeetingID,
		SourceURL:         args.AgendaURL,
		Text:              text,
		ContentHash:       hash,
		ETag:              validators.ETag,
		LastModified:      validators.LastModified,
		SourcePublishedAt: args.AgendaPublishedAt,
	}
	if detectChanges {
		in.Equivalent = func(latest string) bool { return agendadiff.Equivalent(ctx, latest, text) }
		in.DeferChangeEvent = true
	}
	err := pgx.BeginTxFunc(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		version, created, err = w.store.AddAgendaVersionTx(ctx, tx, in)
		if err != nil || !created {
			return err
		}
		if version.ChangeEventPending {
			if err := enqueueDescribeAgendaChange(ctx, tx, w.queue, version); err != nil {
				return err
			}
		}
		if err := w.followUp.AgendaVersionAdded(ctx, tx, version); err != nil {
			return fmt.Errorf("follow up agenda version %d of meeting %s: %w", version.Version, args.MeetingID, err)
		}
		return nil
	})
	return version, created, err
}

func agendaError(agendaURL string, err error) error {
	err = fmt.Errorf("agenda %s: %w", agendaURL, err)
	if sources.Retryable(err) || errors.Is(err, extract.ErrBlocked) {
		return err
	}
	return river.JobCancel(err)
}
