//go:build integration

package jobs_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

type collectingAlerter struct {
	mu     sync.Mutex
	alerts []jobs.QueueAlert
}

func (c *collectingAlerter) Alert(_ context.Context, a jobs.QueueAlert) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.alerts = append(c.alerts, a)
	return nil
}

func (c *collectingAlerter) sent() []jobs.QueueAlert {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]jobs.QueueAlert(nil), c.alerts...)
}

func TestMeasureQueuesAlertsOnceOnADiscardedJob(t *testing.T) {
	pool := testdb.Pool(t)
	now := time.Now().UTC().Truncate(time.Second)
	alerter := &collectingAlerter{}
	h := start(t, pool, jobs.Config{Alerter: alerter, Clock: sourcestest.NewClock(now)})

	finalized := now.Add(-time.Hour)
	if _, err := pool.Exec(t.Context(), `
INSERT INTO river_job (kind, args, queue, state, scheduled_at, finalized_at, max_attempts, attempt)
VALUES ('measure_queues_test', '{}', $1, 'discarded', $2, $2, 5, 5)`, h.queue, finalized); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(t.Context()), `DELETE FROM river_job WHERE kind = 'measure_queues_test'`)
	})

	res, err := h.client.Insert(t.Context(), jobs.MeasureQueuesArgs{Slot: now}, &river.InsertOpts{Queue: h.queue})
	if err != nil {
		t.Fatal(err)
	}
	testdb.WaitForJobState(t, pool, res.Job.ID, "completed")

	alerts := alerter.sent()
	if len(alerts) != 1 || alerts[0].Queue != h.queue || alerts[0].Metric != "discarded_last_day" || alerts[0].Value != "1" {
		t.Fatalf("alerts = %+v, want one discarded alert for %s", alerts, h.queue)
	}

	res, err = h.client.Insert(t.Context(), jobs.MeasureQueuesArgs{Slot: now.Add(time.Minute)}, &river.InsertOpts{Queue: h.queue})
	if err != nil {
		t.Fatal(err)
	}
	testdb.WaitForJobState(t, pool, res.Job.ID, "completed")
	if n := len(alerter.sent()); n != 1 {
		t.Errorf("alerts after a second measurement = %d, want the alert not repeated", n)
	}
}
