package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry"
)

func TestShutdownFitsInsideTheWorkersDrainingWindow(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".railway", "railway.ts"))
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`drainingSeconds:\s*(\d+)`).FindAllSubmatch(raw, -1)
	if len(found) != 1 {
		t.Fatalf("drainingSeconds appears %d times in railway.ts, want once for the worker", len(found))
	}
	seconds, err := strconv.Atoi(string(found[0][1]))
	if err != nil {
		t.Fatal(err)
	}
	window := time.Duration(seconds) * time.Second

	if total := jobDrainTimeout + cleanupTimeout; total >= window {
		t.Errorf("job drain %s + cleanup %s = %s, want under the %s draining window", jobDrainTimeout, cleanupTimeout, total, window)
	}
	if telemetry.FlushTimeout >= cleanupTimeout {
		t.Errorf("telemetry flush %s does not fit in the %s cleanup", telemetry.FlushTimeout, cleanupTimeout)
	}
}

func TestCleanUpRunsEveryStepAndStopsWaitingAtItsTimeout(t *testing.T) {
	blocked := make(chan struct{})
	t.Cleanup(func() { close(blocked) })
	ran := make(chan struct{})
	started := time.Now()

	cleanUp(50*time.Millisecond, []func(){func() { <-blocked }, func() { close(ran) }})

	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("cleanUp took %s with a step that never returns", elapsed)
	}
	select {
	case <-ran:
	default:
		t.Error("a step did not run")
	}
}
