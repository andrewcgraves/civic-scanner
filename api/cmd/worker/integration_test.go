//go:build integration

package main

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry/telemetrytest"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func TestRunWorksJobsUntilCanceled(t *testing.T) {
	t.Setenv("DATABASE_URL", testdb.URL(t))
	t.Setenv("LOG_LEVEL", "error")
	collector := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL())
	pool := testdb.Pool(t)

	inserter, err := jobs.NewClient(pool, slog.New(slog.DiscardHandler), jobs.Config{})
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := inserter.Insert(t.Context(), jobs.CheckAgencyArgs{AgencySlug: "worker-test-" + strconv.FormatInt(time.Now().UnixNano(), 36)}, nil)
	if err != nil {
		t.Fatalf("insert job: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()

	testdb.WaitForJobState(t, pool, inserted.Job.ID, "completed")
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not return after the context was canceled")
	}
	if spans := collector.Spans(); !slices.Contains(spans, telemetrytest.Span{Service: "civic-scanner-worker", Name: "river.work/" + jobs.CheckAgencyArgs{}.Kind()}) {
		t.Errorf("exported spans = %v, want the worked job flushed on exit", spans)
	}
}

func TestRunServesHealthWhileWorking(t *testing.T) {
	t.Setenv("DATABASE_URL", testdb.URL(t))
	t.Setenv("LOG_LEVEL", "error")
	port := freePort(t)
	t.Setenv("WORKER_HEALTH_PORT", port)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()

	url := "http://127.0.0.1:" + port + "/healthz"
	deadline := time.Now().Add(15 * time.Second)
	for {
		if code, _ := getStatus(t, url); code == http.StatusOK {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("run returned before serving health: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s did not return 200 within 15s", url)
		}
		time.Sleep(50 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not return after the context was canceled")
	}
	if _, err := getStatus(t, url); err == nil {
		t.Error("the health listener outlived run")
	}
}

func TestRunFailsWhenTheHealthPortIsTaken(t *testing.T) {
	t.Setenv("DATABASE_URL", testdb.URL(t))
	t.Setenv("LOG_LEVEL", "error")
	port := freePort(t)
	stop, err := serveHealth(port, health{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stop(context.Background()) })
	t.Setenv("WORKER_HEALTH_PORT", port)

	if err := run(t.Context()); err == nil || !strings.Contains(err.Error(), "worker health") {
		t.Fatalf("run = %v, want the worker health listen error", err)
	}
}

func TestRunInitialisesFeatureFlags(t *testing.T) {
	t.Setenv("DATABASE_URL", testdb.URL(t))
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("POSTHOG_API_KEY", "phc_test")
	t.Setenv("POSTHOG_HOST", "://not-a-url")
	err := run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "feature flags") {
		t.Fatalf("run() = %v, want a feature flags error", err)
	}
}
