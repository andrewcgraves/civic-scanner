package jobs

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/extract"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/llm"
	"github.com/andrewcgraves/civic-scanner/api/internal/screen"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

const (
	defaultQueueWorkers = 10
)

type Config struct {
	Registry       *sources.Registry
	Fetcher        fetch.Fetcher
	Fallback       fetch.Fetcher
	Screener       fetch.Fetcher
	Extractor      TextExtractor
	Clock          clock.Clock
	CheckHourUTC   int
	Heartbeat      Heartbeat
	AgendaGrace    time.Duration
	Enabled        featureflags.Func
	FollowUp       FollowUp
	AgendaFollowUp AgendaFollowUp
	Storage        storage.Store
	Audio          AudioDownloader
	AudioTimeout   time.Duration
	AudioFollowUp  AudioFollowUp
	AudioQueue     string
	AudioTempDir   string
	Transcription  Transcription
	LLM            llm.Client
	SummaryTier    llm.Tier
	TranscriptTier llm.Tier
	LLMTimeout     time.Duration
	Webhooks       Webhooks
	WebhookQueue   string
	Queue          string
	NoPeriodicJobs bool
	Alerter        Alerter
}

func (c Config) withDefaults(logger *slog.Logger, st *store.Store) Config {
	if c.Clock == nil {
		c.Clock = clock.UTC{}
	}
	if c.Enabled == nil {
		c.Enabled = featureflags.Enabled
	}
	if c.Queue == "" {
		c.Queue = river.QueueDefault
	}
	if c.AudioQueue == "" {
		c.AudioQueue = AudioQueue
	}
	if c.WebhookQueue == "" {
		c.WebhookQueue = WebhookQueue
	}
	if c.FollowUp == nil {
		c.FollowUp = FollowUps{
			EnqueueProcessAgenda{Queue: c.Queue},
			EnqueueDownloadAudio{Queue: c.AudioQueue, Store: st, Clock: c.Clock, Enabled: c.Enabled},
			EnqueueSaveBoardRoster{Queue: c.Queue, Registry: c.Registry, Clock: c.Clock},
		}
	}
	if c.AgendaGrace <= 0 {
		c.AgendaGrace = config.DefaultAgendaRefreshGrace
	}
	if c.AudioTimeout <= 0 {
		c.AudioTimeout = defaultAudioTimeout
	}
	if c.Storage == nil {
		c.Storage = unconfiguredStorage()
	}
	if c.AudioFollowUp == nil {
		c.AudioFollowUp = EnqueueTranscribeAudio{Queue: c.AudioQueue, Enabled: c.Enabled, Logger: logger}
	}
	if c.Transcription.FollowUp == nil {
		c.Transcription.FollowUp = EnqueueSummarizeTranscript{Queue: c.Queue, Enabled: c.Enabled, Logger: logger}
	}
	c.Transcription = c.Transcription.withDefaults()
	if c.Extractor == nil {
		c.Extractor = extract.New(config.Extract{})
	}
	if c.AgendaFollowUp == nil {
		c.AgendaFollowUp = EnqueueSummarizeAgenda{Queue: c.Queue, Logger: logger}
	}
	if c.SummaryTier == "" {
		c.SummaryTier = llm.TierRoutine
	}
	if c.TranscriptTier == "" {
		c.TranscriptTier = llm.TierRoutine
	}
	if c.LLMTimeout <= 0 {
		c.LLMTimeout = defaultLLMTimeout
	}
	return c
}

func NewClient(pool *pgxpool.Pool, logger *slog.Logger, cfg Config) (*river.Client[pgx.Tx], error) {
	st := store.New(pool)
	cfg = cfg.withDefaults(logger, st)
	summaryLLM := guardLLM(cfg.LLM, newLLMBreaker(cfg.Clock, llmAccountCooldown))

	workers := river.NewWorkers()
	river.AddWorker(workers, &CheckAgencyWorker{
		logger:   logger,
		pool:     pool,
		store:    st,
		registry: cfg.Registry,
		clock:    cfg.Clock,
		grace:    cfg.AgendaGrace,
		enabled:  cfg.Enabled,
		followUp: cfg.FollowUp,
	})
	river.AddWorker(workers, &ProcessAgendaWorker{
		logger:    logger,
		pool:      pool,
		store:     st,
		fetcher:   cfg.Fetcher,
		fallback:  cfg.Fallback,
		extractor: cfg.Extractor,
		enabled:   cfg.Enabled,
		followUp:  cfg.AgendaFollowUp,
		queue:     cfg.Queue,
	})
	river.AddWorker(workers, &SaveBoardRosterWorker{
		logger:   logger,
		store:    st,
		registry: cfg.Registry,
		enabled:  cfg.Enabled,
	})
	river.AddWorker(workers, &DownloadAudioWorker{
		logger:     logger,
		pool:       pool,
		store:      st,
		storage:    cfg.Storage,
		downloader: cfg.Audio,
		clock:      cfg.Clock,
		enabled:    cfg.Enabled,
		followUp:   cfg.AudioFollowUp,
		timeout:    cfg.AudioTimeout,
		tempDir:    cfg.AudioTempDir,
	})
	river.AddWorker(workers, &SummarizeAgendaWorker{
		logger:     logger,
		store:      st,
		llm:        summaryLLM,
		tier:       cfg.SummaryTier,
		llmTimeout: cfg.LLMTimeout,
		enabled:    cfg.Enabled,
	})
	river.AddWorker(workers, &EnqueueAgendaSummariesWorker{
		logger:  logger,
		store:   st,
		clock:   cfg.Clock,
		llm:     cfg.LLM,
		enabled: cfg.Enabled,
		queue:   cfg.Queue,
	})
	river.AddWorker(workers, &DescribeAgendaChangeWorker{
		logger:     logger,
		store:      st,
		clock:      cfg.Clock,
		llm:        summaryLLM,
		tier:       cfg.SummaryTier,
		llmTimeout: cfg.LLMTimeout,
		enabled:    cfg.Enabled,
	})
	river.AddWorker(workers, &EnqueueAgendaChangesWorker{
		logger: logger,
		store:  st,
		clock:  cfg.Clock,
		queue:  cfg.Queue,
	})
	river.AddWorker(workers, &TranscribeAudioWorker{
		logger:   logger,
		pool:     pool,
		store:    st,
		storage:  cfg.Storage,
		settings: cfg.Transcription,
		enabled:  cfg.Enabled,
		clock:    cfg.Clock,
		tempDir:  cfg.AudioTempDir,
	})
	river.AddWorker(workers, &EnqueueTranscriptionsWorker{
		logger:      logger,
		store:       st,
		transcriber: cfg.Transcription.Client,
		enabled:     cfg.Enabled,
		queue:       cfg.AudioQueue,
	})
	river.AddWorker(workers, &SummarizeTranscriptWorker{
		logger:     logger,
		store:      st,
		llm:        summaryLLM,
		tier:       cfg.TranscriptTier,
		llmTimeout: cfg.LLMTimeout,
		enabled:    cfg.Enabled,
	})
	river.AddWorker(workers, &EnqueueTranscriptSummariesWorker{
		logger:  logger,
		store:   st,
		clock:   cfg.Clock,
		llm:     cfg.LLM,
		enabled: cfg.Enabled,
		queue:   cfg.Queue,
	})
	river.AddWorker(workers, &DeleteExpiredAudioWorker{
		logger:  logger,
		store:   st,
		storage: cfg.Storage,
		clock:   cfg.Clock,
		enabled: cfg.Enabled,
	})
	delivery := &webhooks.Delivery{
		Store:     st,
		Sealer:    cfg.Webhooks.Sealer,
		Sender:    cfg.Webhooks.Sender,
		Addresses: cfg.Webhooks.Addresses,
		WebURL:    cfg.Webhooks.PublicWebURL,
		Enabled:   cfg.Enabled,
		Clock:     cfg.Clock,
		Logger:    logger,
	}
	river.AddWorker(workers, &EnqueueWebhookFanOutsWorker{
		logger:   logger,
		store:    st,
		delivery: delivery,
		queue:    cfg.Queue,
	})
	river.AddWorker(workers, &FanOutWebhooksWorker{
		logger:       logger,
		pool:         pool,
		store:        st,
		enabled:      cfg.Enabled,
		deliverQueue: cfg.WebhookQueue,
		promptQueue:  cfg.Queue,
	})
	river.AddWorker(workers, &RunDirectedPromptsWorker{
		logger:       logger,
		pool:         pool,
		store:        st,
		llm:          summaryLLM,
		llmTimeout:   cfg.LLMTimeout,
		enabled:      cfg.Enabled,
		deliverQueue: cfg.WebhookQueue,
	})
	river.AddWorker(workers, &DeliverWebhookWorker{
		delivery: delivery,
		clock:    cfg.Clock,
	})
	river.AddWorker(workers, &DeliverWebhookTestWorker{
		logger:   logger,
		delivery: delivery,
	})
	river.AddWorker(workers, &ScreenAgencyWorker{
		logger:   logger,
		store:    st,
		screener: screen.Screener{Fetcher: cfg.Screener},
		clock:    cfg.Clock,
		enabled:  cfg.Enabled,
	})
	river.AddWorker(workers, &EnqueueAgencyChecksWorker{
		logger:    logger,
		store:     st,
		enabled:   cfg.Enabled,
		queue:     cfg.Queue,
		heartbeat: cfg.Heartbeat,
	})
	river.AddWorker(workers, &DeleteOldWebhookAttemptsWorker{
		logger:  logger,
		store:   st,
		clock:   cfg.Clock,
		enabled: cfg.Enabled,
	})
	river.AddWorker(workers, &ReportStaleAgenciesWorker{
		logger:   logger,
		store:    st,
		registry: cfg.Registry,
		clock:    cfg.Clock,
		enabled:  cfg.Enabled,
		alerter:  cfg.Alerter,
	})
	river.AddWorker(workers, &MeasureQueuesWorker{
		logger: logger,
		store:  st,
		clock:  cfg.Clock,
		thresholds: map[string]queueThreshold{
			cfg.Queue:        defaultQueueThreshold,
			cfg.AudioQueue:   audioQueueThreshold,
			cfg.WebhookQueue: webhookQueueThreshold,
		},
		alerter: cfg.Alerter,
	})

	var periodic []*river.PeriodicJob
	if !cfg.NoPeriodicJobs {
		schedule := dailySchedule{hourUTC: cfg.CheckHourUTC}
		periodic = append(periodic, river.NewPeriodicJob(
			schedule,
			periodicChecks(schedule, cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: EnqueueAgencyChecksArgs{}.Kind(), RunOnStart: true},
		), river.NewPeriodicJob(
			river.PeriodicInterval(summarySweepInterval),
			periodicSummarySweep(cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: EnqueueAgendaSummariesArgs{}.Kind(), RunOnStart: true},
		), river.NewPeriodicJob(
			river.PeriodicInterval(changeSweepInterval),
			periodicChangeSweep(cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: EnqueueAgendaChangesArgs{}.Kind(), RunOnStart: true},
		))
		periodic = append(periodic, river.NewPeriodicJob(
			river.PeriodicInterval(transcriptSweepInterval),
			periodicTranscriptSweep(cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: EnqueueTranscriptionsArgs{}.Kind(), RunOnStart: true},
		), river.NewPeriodicJob(
			river.PeriodicInterval(transcriptSummarySweepInterval),
			periodicTranscriptSummarySweep(cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: EnqueueTranscriptSummariesArgs{}.Kind(), RunOnStart: true},
		))
		periodic = append(periodic, river.NewPeriodicJob(
			river.PeriodicInterval(webhookSweepInterval),
			periodicWebhookSweep(cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: EnqueueWebhookFanOutsArgs{}.Kind(), RunOnStart: true},
		))
		staleReport := staleAgencyReportSchedule(cfg.CheckHourUTC)
		periodic = append(periodic, river.NewPeriodicJob(
			staleReport,
			periodicStaleAgencyReport(staleReport, cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: ReportStaleAgenciesArgs{}.Kind(), RunOnStart: true},
		))
		retention := dailySchedule{hourUTC: audioRetentionHourUTC}
		periodic = append(periodic, river.NewPeriodicJob(
			retention,
			periodicAudioRetention(retention, cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: DeleteExpiredAudioArgs{}.Kind(), RunOnStart: true},
		))
		attemptRetention := dailySchedule{hourUTC: webhookAttemptRetentionHourUTC}
		periodic = append(periodic, river.NewPeriodicJob(
			attemptRetention,
			periodicWebhookAttemptRetention(attemptRetention, cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: DeleteOldWebhookAttemptsArgs{}.Kind(), RunOnStart: true},
		))
		periodic = append(periodic, river.NewPeriodicJob(
			river.PeriodicInterval(queueMeasureInterval),
			periodicQueueMeasure(cfg.Clock, cfg.Queue),
			&river.PeriodicJobOpts{ID: MeasureQueuesArgs{}.Kind(), RunOnStart: true},
		))
	}

	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:                      logger,
		CancelledJobRetentionPeriod: summaryFailureBackoff,
		DiscardedJobRetentionPeriod: summaryFailureBackoff,
		Queues: map[string]river.QueueConfig{
			cfg.Queue:        {MaxWorkers: defaultQueueWorkers},
			cfg.AudioQueue:   {MaxWorkers: audioQueueWorkers},
			cfg.WebhookQueue: {MaxWorkers: webhookQueueWorkers},
		},
		Workers:      workers,
		PeriodicJobs: periodic,
		Middleware:   []rivertype.Middleware{otelriver.NewMiddleware(&otelriver.MiddlewareConfig{EnableWorkSpanJobKindSuffix: true})},
	})
}

func unconfiguredStorage() storage.Store {
	store, _ := storage.New(config.Storage{})
	return store
}
