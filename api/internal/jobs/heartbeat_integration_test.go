//go:build integration

package jobs_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

type countingHeartbeat struct {
	beats atomic.Int32
	err   error
}

func (c *countingHeartbeat) Beat(context.Context) error {
	c.beats.Add(1)
	return c.err
}

func TestDailyCheckSendsOneHeartbeatPerSlot(t *testing.T) {
	pool := testdb.Pool(t)
	beat := &countingHeartbeat{}
	h := start(t, pool, jobs.Config{Heartbeat: beat})

	slot := time.Now().UTC().Truncate(24 * time.Hour).Add(2 * time.Hour)
	if !h.enqueueChecks(slot) {
		t.Fatal("first enqueue skipped as duplicate")
	}
	if n := beat.beats.Load(); n != 1 {
		t.Fatalf("heartbeats after the daily check = %d, want 1", n)
	}
	if h.enqueueChecks(slot) {
		t.Fatal("second enqueue for the same slot was not skipped")
	}
	if n := beat.beats.Load(); n != 1 {
		t.Errorf("heartbeats after a duplicate slot = %d, want 1", n)
	}
}

func TestDailyCheckCompletesWhenTheHeartbeatFails(t *testing.T) {
	pool := testdb.Pool(t)
	beat := &countingHeartbeat{err: errors.New("heartbeat: status 503")}
	h := start(t, pool, jobs.Config{Heartbeat: beat})

	if !h.enqueueChecks(time.Now().UTC().Truncate(24 * time.Hour).Add(3 * time.Hour)) {
		t.Fatal("enqueue skipped as duplicate")
	}
	if n := beat.beats.Load(); n != 1 {
		t.Errorf("heartbeats = %d, want 1", n)
	}
}

func TestDailyCheckWithFlagOffSendsNoHeartbeat(t *testing.T) {
	pool := testdb.Pool(t)
	beat := &countingHeartbeat{}
	h := start(t, pool, jobs.Config{
		Heartbeat: beat,
		Enabled:   func(context.Context, featureflags.Key) bool { return false },
	})

	if !h.enqueueChecks(time.Now().UTC().Truncate(24 * time.Hour).Add(4 * time.Hour)) {
		t.Fatal("enqueue skipped as duplicate")
	}
	if n := beat.beats.Load(); n != 0 {
		t.Errorf("heartbeats with the flag off = %d, want 0", n)
	}
}
