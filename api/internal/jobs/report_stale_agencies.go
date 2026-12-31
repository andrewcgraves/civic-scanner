package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	staleAgencyThreshold        = 48 * time.Hour
	staleAgencyReportDelayHours = 2

	metricStaleAgencyChecks = "stale_agency_checks"
)

type ReportStaleAgenciesArgs struct {
	Slot time.Time `json:"slot"`
}

func (ReportStaleAgenciesArgs) Kind() string { return "report_stale_agencies" }

func (ReportStaleAgenciesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: checkMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByQueue: true},
	}
}

type staleAgencyStore interface {
	ListStaleAgencies(ctx context.Context, slugs []string, before time.Time) ([]store.StaleAgency, error)
}

type ReportStaleAgenciesWorker struct {
	river.WorkerDefaults[ReportStaleAgenciesArgs]

	logger   *slog.Logger
	store    staleAgencyStore
	registry *sources.Registry
	clock    clock.Clock
	enabled  featureflags.Func
	alerter  Alerter
}

func (w *ReportStaleAgenciesWorker) Work(ctx context.Context, job *river.Job[ReportStaleAgenciesArgs]) error {
	logger := w.logger.With("job_id", job.ID, "slot", job.Args.Slot)
	if !w.enabled(ctx, featureflags.CheckAgencies) {
		logger.InfoContext(ctx, "stale agency checks not reported: flag off", "flag", featureflags.CheckAgencies)
		return nil
	}
	slugs := w.registry.Slugs()
	stale, err := w.store.ListStaleAgencies(ctx, slugs, w.clock.Now().Add(-staleAgencyThreshold))
	if err != nil {
		return err
	}
	if len(stale) == 0 {
		logger.InfoContext(ctx, "no stale agency checks", "source_adapters", len(slugs), "threshold", staleAgencyThreshold.String())
		return nil
	}
	alert := staleAgencyAlert(stale)
	logger.ErrorContext(ctx, "stale agency checks alert", "metric", alert.Metric, "value", alert.Value, "threshold", alert.Threshold, "alert", alert.Text)
	if w.alerter == nil {
		return nil
	}
	if err := w.alerter.Alert(ctx, alert); err != nil {
		return fmt.Errorf("post stale agency checks alert: %w", err)
	}
	return nil
}

func staleAgencyAlert(stale []store.StaleAgency) Alert {
	slugs := make([]string, 0, len(stale))
	agencies := make([]string, 0, len(stale))
	for _, a := range stale {
		slugs = append(slugs, a.Slug)
		agencies = append(agencies, fmt.Sprintf("%s (none since %s)", a.Name, a.LastCheckedAt.UTC().Format("2006-01-02 15:04 UTC")))
	}
	return Alert{
		Text:      fmt.Sprintf("No successful agency check for over %d hours: %s", int(staleAgencyThreshold.Hours()), strings.Join(agencies, ", ")),
		Metric:    metricStaleAgencyChecks,
		Value:     strings.Join(slugs, ","),
		Threshold: staleAgencyThreshold.String(),
	}
}

func staleAgencyReportSchedule(checkHourUTC int) dailySchedule {
	return dailySchedule{hourUTC: (checkHourUTC + staleAgencyReportDelayHours) % 24}
}

func periodicStaleAgencyReport(schedule dailySchedule, clock clock.Clock, queue string) river.PeriodicJobConstructor {
	return func() (river.JobArgs, *river.InsertOpts) {
		return ReportStaleAgenciesArgs{Slot: schedule.last(clock.Now().Add(scheduleSlack))}, &river.InsertOpts{Queue: queue}
	}
}
