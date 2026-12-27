//go:build integration

package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func queueHealthJob(t *testing.T, pool *pgxpool.Pool, queue, state string, scheduledAt time.Time, finalizedAt *time.Time) {
	t.Helper()
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
INSERT INTO river_job (kind, args, queue, state, scheduled_at, finalized_at, max_attempts, attempt)
VALUES ('queue_health_store_test', '{}', $1, $2, $3, $4, 5, 1)`, queue, state, scheduledAt, finalizedAt); err != nil {
		t.Fatalf("insert %s job: %v", state, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM river_job WHERE queue = $1`, queue)
	})
}

func TestQueueHealthReportsOldestAvailableAndRecentDiscards(t *testing.T) {
	pool := testdb.Pool(t)
	s := store.New(pool)
	busy := "queue_health_busy_" + uuid.NewString()[:8]
	idle := "queue_health_idle_" + uuid.NewString()[:8]
	now := time.Now().UTC().Truncate(time.Microsecond)
	oldest := now.Add(-3 * time.Hour)
	recent := now.Add(-time.Hour)
	stale := now.Add(-48 * time.Hour)

	queueHealthJob(t, pool, busy, "available", oldest, nil)
	queueHealthJob(t, pool, busy, "available", now.Add(-time.Minute), nil)
	queueHealthJob(t, pool, busy, "scheduled", now.Add(-5*time.Hour), nil)
	queueHealthJob(t, pool, busy, "running", now.Add(-6*time.Hour), nil)
	queueHealthJob(t, pool, busy, "discarded", stale, &recent)
	queueHealthJob(t, pool, busy, "discarded", stale, &recent)
	queueHealthJob(t, pool, busy, "discarded", stale, &stale)
	queueHealthJob(t, pool, busy, "completed", stale, &recent)
	queueHealthJob(t, pool, idle, "completed", stale, &recent)

	got, err := s.QueueHealth(t.Context(), store.QueueHealthParams{Queues: []string{idle, busy}, DiscardedSince: now.Add(-24 * time.Hour)})
	if err != nil {
		t.Fatalf("QueueHealth: %v", err)
	}
	if len(got) != 2 || got[0].Queue != idle || got[1].Queue != busy {
		t.Fatalf("QueueHealth = %+v, want %s then %s", got, idle, busy)
	}
	if !got[0].OldestAvailable.IsZero() || got[0].Discarded != 0 {
		t.Errorf("idle queue = %+v, want no available jobs and no discards", got[0])
	}
	if !got[1].OldestAvailable.Equal(oldest) || got[1].Discarded != 2 {
		t.Errorf("busy queue = %+v, want oldest available %s and 2 discards in the window", got[1], oldest)
	}
}
