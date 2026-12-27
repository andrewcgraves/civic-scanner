package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	queueMeasureInterval = 15 * time.Minute
	queueAlertRepeat     = 6 * time.Hour
	discardedWindow      = 24 * time.Hour

	metricOldestAvailable = "oldest_available_age"
	metricDiscarded       = "discarded_last_day"
)

type queueThreshold struct {
	oldestAvailable time.Duration
	discarded       int
}

var (
	defaultQueueThreshold = queueThreshold{oldestAvailable: time.Hour, discarded: 1}
	audioQueueThreshold   = queueThreshold{oldestAvailable: 6 * time.Hour, discarded: 1}
	webhookQueueThreshold = queueThreshold{oldestAvailable: 30 * time.Minute, discarded: 10}
)

type MeasureQueuesArgs struct {
	Slot time.Time `json:"slot"`
}

func (MeasureQueuesArgs) Kind() string { return "measure_queues" }

func (MeasureQueuesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: checkMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByQueue: true},
	}
}

type QueueAlert struct {
	Text      string `json:"text"`
	Queue     string `json:"queue"`
	Metric    string `json:"metric"`
	Value     string `json:"value"`
	Threshold string `json:"threshold"`
}

type Alerter interface {
	Alert(ctx context.Context, alert QueueAlert) error
}

type queueHealthStore interface {
	QueueHealth(ctx context.Context, p store.QueueHealthParams) ([]store.QueueHealth, error)
}

type queueCondition struct {
	queue  string
	metric string
}

type MeasureQueuesWorker struct {
	river.WorkerDefaults[MeasureQueuesArgs]

	logger     *slog.Logger
	store      queueHealthStore
	clock      clock.Clock
	thresholds map[string]queueThreshold
	alerter    Alerter

	mu      sync.Mutex
	alerted map[queueCondition]time.Time
}

func (w *MeasureQueuesWorker) Work(ctx context.Context, job *river.Job[MeasureQueuesArgs]) error {
	now := w.clock.Now()
	queues := slices.Sorted(func(yield func(string) bool) {
		for q := range w.thresholds {
			if !yield(q) {
				return
			}
		}
	})
	health, err := w.store.QueueHealth(ctx, store.QueueHealthParams{Queues: queues, DiscardedSince: now.Add(-discardedWindow)})
	if err != nil {
		return err
	}
	for _, h := range health {
		threshold := w.thresholds[h.Queue]
		var age time.Duration
		if !h.OldestAvailable.IsZero() {
			age = max(now.Sub(h.OldestAvailable), 0).Truncate(time.Second)
		}
		w.logger.InfoContext(ctx, "river queue measured", "job_id", job.ID, "queue", h.Queue,
			metricOldestAvailable, age.String(), "oldest_available_seconds", int64(age.Seconds()), metricDiscarded, h.Discarded)
		w.check(ctx, now, queueCondition{queue: h.Queue, metric: metricOldestAvailable}, age > threshold.oldestAvailable, QueueAlert{
			Text:      fmt.Sprintf("River queue %s: the oldest available job has waited %s (threshold %s)", h.Queue, age, threshold.oldestAvailable),
			Value:     age.String(),
			Threshold: threshold.oldestAvailable.String(),
		})
		w.check(ctx, now, queueCondition{queue: h.Queue, metric: metricDiscarded}, h.Discarded >= threshold.discarded, QueueAlert{
			Text:      fmt.Sprintf("River queue %s: %d jobs discarded in the last day (threshold %d)", h.Queue, h.Discarded, threshold.discarded),
			Value:     fmt.Sprint(h.Discarded),
			Threshold: fmt.Sprint(threshold.discarded),
		})
	}
	return nil
}

func (w *MeasureQueuesWorker) check(ctx context.Context, now time.Time, c queueCondition, crossed bool, alert QueueAlert) {
	if !w.due(now, c, crossed) {
		return
	}
	alert.Queue, alert.Metric = c.queue, c.metric
	w.logger.ErrorContext(ctx, "river queue alert", "queue", c.queue, "metric", c.metric, "value", alert.Value, "threshold", alert.Threshold, "alert", alert.Text)
	if w.alerter == nil {
		return
	}
	if err := w.alerter.Alert(ctx, alert); err != nil {
		w.logger.WarnContext(ctx, "river queue alert not posted", "queue", c.queue, "metric", c.metric, "error", err)
	}
}

func (w *MeasureQueuesWorker) due(now time.Time, c queueCondition, crossed bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !crossed {
		delete(w.alerted, c)
		return false
	}
	if last, ok := w.alerted[c]; ok && now.Sub(last) < queueAlertRepeat {
		return false
	}
	if w.alerted == nil {
		w.alerted = map[queueCondition]time.Time{}
	}
	w.alerted[c] = now
	return true
}

func periodicQueueMeasure(clock clock.Clock, queue string) river.PeriodicJobConstructor {
	return func() (river.JobArgs, *river.InsertOpts) {
		return MeasureQueuesArgs{Slot: clock.Now().UTC().Truncate(queueMeasureInterval)}, &river.InsertOpts{Queue: queue}
	}
}
