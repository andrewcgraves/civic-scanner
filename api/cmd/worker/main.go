package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/extract"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/llm"
	"github.com/andrewcgraves/civic-scanner/api/internal/media"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry"
	"github.com/andrewcgraves/civic-scanner/api/internal/transcribe"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
	"github.com/andrewcgraves/civic-scanner/api/migrations"
)

const (
	jobDrainTimeout    = 20 * time.Second
	cleanupTimeout     = 6 * time.Second
	schemaWaitTimeout  = 10 * time.Minute
	schemaWaitInterval = 5 * time.Second
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := dispatch(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func dispatch(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	switch {
	case len(args) == 0:
		return run(ctx)
	case len(args) == 1 && isHelp(args[0]):
		_, err := io.WriteString(stdout, workerHelp)
		return err
	case args[0] == checkAgencyCommand:
		return checkAgency(ctx, args[1:], stdout, stderr, river.QueueDefault)
	case args[0] == setRoleCommand:
		return setRole(ctx, args[1:], stdout)
	case args[0] == resealCommand:
		return resealWebhookSecrets(ctx, args[1:], stdout)
	default:
		return errWorkerUsage
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := config.NewLogger(cfg)
	var cleanups []func()
	defer func() { cleanUp(cleanupTimeout, cleanups) }()

	stopTelemetry, err := telemetry.Start(ctx, cfg.Telemetry, "civic-scanner-worker", version, logger)
	if err != nil {
		return err
	}
	cleanups = append(cleanups, stopTelemetry)

	maxConns, err := config.DatabaseMaxConns(config.WorkerDatabaseMaxConns)
	if err != nil {
		return err
	}
	pool, err := store.Open(ctx, cfg.DatabaseURL, maxConns)
	if err != nil {
		return err
	}
	cleanups = append(cleanups, pool.Close)

	if err := migrations.WaitUntilCurrent(ctx, pool, schemaWaitTimeout, schemaWaitInterval, logger); err != nil {
		return err
	}

	shutdownFlags, err := featureflags.Init(ctx, cfg.FeatureFlags, logger, featureflags.WithLastKnown(store.New(pool)))
	if err != nil {
		return err
	}
	cleanups = append(cleanups, shutdownFlags)

	bucket, err := storage.New(cfg.Storage)
	if err != nil {
		return err
	}

	firecrawl := fetch.NewFirecrawl(cfg.Fetch, fetch.WithLogger(logger))
	fetcher := fetch.NewFallback(fetch.NewPlain(cfg.Fetch, fetch.WithLogger(logger)), firecrawl)
	audio := media.NewDownloader(cfg.Audio, cfg.Fetch.UserAgent)
	pdfExtractor := extract.NewSubprocess(cfg.Extract)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fetcher, Clock: clock.UTC{}, Logger: logger}, adapters)
	var summarizer llm.Client
	if cfg.LLM.APIKey.IsSet() {
		summarizer = llm.New(cfg.LLM)
	}
	var transcriber transcribe.Client
	if cfg.Transcription.APIKey.IsSet() {
		transcriber = transcribe.New(cfg.Transcription, transcribe.WithSplitter(media.NewSplitter(audio.Tool)))
	}
	var alerter jobs.Alerter
	if cfg.QueueAlerts.URL.IsSet() {
		alerter = jobs.URLAlerter{URL: cfg.QueueAlerts.URL.Reveal()}
	}
	var sealer *webhooks.Sealer
	if cfg.Webhooks.Configured() {
		if sealer, err = webhooks.NewSealer(cfg.Webhooks.SecretKey, cfg.Webhooks.PreviousKey); err != nil {
			return err
		}
	}
	var heartbeat jobs.Heartbeat
	if cfg.Ingest.HeartbeatURL.IsSet() {
		heartbeat = jobs.URLHeartbeat{URL: cfg.Ingest.HeartbeatURL.Reveal()}
	}
	client, err := jobs.NewClient(pool, logger, jobs.Config{
		Registry:     registry,
		Fetcher:      fetcher,
		Fallback:     firecrawl,
		Screener:     firecrawl,
		Extractor:    &extract.Extractor{PDF: pdfExtractor},
		CheckHourUTC: cfg.Ingest.CheckHourUTC,
		AgendaGrace:  cfg.Ingest.AgendaRefreshGrace,
		Heartbeat:    heartbeat,
		Storage:      bucket,
		Audio:        audio,
		AudioTimeout: cfg.Audio.Timeout,
		LLM:          summarizer,
		SummaryTier:  llm.Tier(cfg.Summary.AgendaTier),
		LLMTimeout:   cfg.LLM.Timeout,
		Webhooks:     jobs.Webhooks{Sealer: sealer, Sender: webhooks.NewSender(cfg.Fetch.UserAgent), PublicWebURL: cfg.Web.PublicURL},
		Alerter:      alerter,
		Transcription: jobs.Transcription{
			Client:          transcriber,
			Model:           cfg.Transcription.Provider + "/" + cfg.Transcription.Model,
			ProviderOptions: cfg.Transcription.ProviderOptions,
			Timeout:         cfg.Transcribe.Timeout,
			MaxDuration:     cfg.Transcribe.MaxDuration,
			MaxAudioBytes:   cfg.Transcribe.MaxAudioBytes,
			Concurrency:     cfg.Transcribe.Concurrency,
			ChunkRetries:    cfg.Transcribe.ChunkRetries,
		},
	})
	if err != nil {
		return err
	}
	if err := client.Start(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	if cfg.WorkerHealth.Enabled() {
		stopHealth, err := serveHealth(cfg.WorkerHealth.Port, health{ping: pool.Ping, stopped: client.Stopped(), logger: logger})
		if err != nil {
			return errors.Join(fmt.Errorf("worker health: %w", err), client.Stop(context.WithoutCancel(ctx)))
		}
		cleanups = append(cleanups, func() {
			healthCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
			defer cancel()
			_ = stopHealth(healthCtx)
		})
	}
	logger.InfoContext(ctx, "worker started", "version", version, "source_adapters", registry.Slugs(), "check_hour_utc", cfg.Ingest.CheckHourUTC,
		"heartbeat_configured", heartbeat != nil,
		"agenda_refresh_grace", cfg.Ingest.AgendaRefreshGrace.String(),
		"pdf_extractor", pdfExtractor.Binary, "agenda_summary_tier", cfg.Summary.AgendaTier, "llm_configured", summarizer != nil, "llm_provider", cfg.LLM.Provider,
		"audio_limit", audio.Tool.Limit, "ffmpeg", audio.Tool.FFmpeg, "yt_dlp", audio.Tool.YTDLP,
		"storage_configured", cfg.Storage.Configured(), "transcription_configured", transcriber != nil,
		"webhooks_configured", sealer != nil, "db_max_conns", pool.Config().MaxConns, "health_port", cfg.WorkerHealth.Port,
		"queue_alert_url_configured", alerter != nil)
	if _, err := os.Stat(pdfExtractor.Binary); err != nil {
		logger.WarnContext(ctx, "pdf extractor not found: PDF agendas will be cancelled; build it next to the worker or set EXTRACT_PDF_BINARY",
			"pdf_extractor", pdfExtractor.Binary, "error", err)
	}
	if _, err := os.Stat(audio.Tool.Limit); err != nil {
		logger.WarnContext(ctx, "audio limit binary not found: recording downloads will be cancelled; build it next to the worker or set AUDIO_LIMIT_BINARY",
			"audio_limit", audio.Tool.Limit, "error", err)
	}
	if !cfg.Storage.Configured() {
		logger.WarnContext(ctx, "object storage not configured: download_audio jobs will be cancelled; set the STORAGE_* variables before turning on the flag",
			"flag", featureflags.DownloadAudio, "flag_on_now", featureflags.Enabled(ctx, featureflags.DownloadAudio))
	}
	if removed, err := jobs.SweepAudioTemp("", cfg.Audio.Timeout+time.Hour, clock.System{}); err != nil {
		logger.WarnContext(ctx, "stale audio temp directories not swept", "error", err)
	} else if removed > 0 {
		logger.InfoContext(ctx, "stale audio temp directories removed", "count", removed)
	}

	<-ctx.Done()
	logger.InfoContext(ctx, "worker shutting down")
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jobDrainTimeout)
	defer cancel()
	return client.Stop(stopCtx)
}

func cleanUp(timeout time.Duration, steps []func()) {
	var wg sync.WaitGroup
	for _, step := range steps {
		wg.Go(step)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}
