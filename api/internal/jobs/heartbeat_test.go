package jobs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

type fakeHeartbeat struct {
	mu    sync.Mutex
	beats int
	err   error
}

func (f *fakeHeartbeat) Beat(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.beats++
	return f.err
}

func (f *fakeHeartbeat) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.beats
}

func TestURLHeartbeatGetsTheURL(t *testing.T) {
	var method, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.RequestURI()
		_, _ = w.Write([]byte("OK"))
	}))
	t.Cleanup(srv.Close)

	if err := (URLHeartbeat{URL: srv.URL + "/ping/abc?rid=1", Client: srv.Client()}).Beat(t.Context()); err != nil {
		t.Fatalf("Beat: %v", err)
	}
	if method != http.MethodGet || path != "/ping/abc?rid=1" {
		t.Errorf("request = %s %s, want GET /ping/abc?rid=1", method, path)
	}
}

func TestURLHeartbeatFailsOnANon2xxStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	err := URLHeartbeat{URL: srv.URL + "/secret-token"}.Beat(t.Context())
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Beat = %v, want a 404 error", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("error repeats the URL: %v", err)
	}
}

func TestURLHeartbeatErrorLeavesOutTheURLPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL + "/secret-token"
	srv.Close()

	err := URLHeartbeat{URL: url}.Beat(t.Context())
	if err == nil {
		t.Fatal("Beat to a closed server succeeded")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("error repeats the URL: %v", err)
	}
}

func TestURLHeartbeatRejectsAnInvalidURLWithoutRepeatingIt(t *testing.T) {
	err := URLHeartbeat{URL: "http://secret-token\x7f"}.Beat(t.Context())
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("Beat = %v, want an error without the URL", err)
	}
}

func TestURLHeartbeatTimesOut(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := (URLHeartbeat{URL: srv.URL}).Beat(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Beat = %v, want a deadline error", err)
	}
}

func enqueueChecksJob() *river.Job[EnqueueAgencyChecksArgs] {
	return &river.Job[EnqueueAgencyChecksArgs]{JobRow: &rivertype.JobRow{ID: 2}}
}

func TestEnqueueAgencyChecksWithFlagOffSendsNoHeartbeat(t *testing.T) {
	beat := &fakeHeartbeat{}
	w := &EnqueueAgencyChecksWorker{logger: discard, enabled: flag(false), heartbeat: beat}
	if err := w.Work(t.Context(), enqueueChecksJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if n := beat.count(); n != 0 {
		t.Errorf("heartbeats = %d with the flag off, want 0", n)
	}
}

func TestEnqueueAgencyChecksBeatLogsAFailedHeartbeat(t *testing.T) {
	beat := &fakeHeartbeat{err: errors.New("heartbeat: status 503")}
	logs := &strings.Builder{}
	w := &EnqueueAgencyChecksWorker{heartbeat: beat}
	w.beat(t.Context(), slog.New(slog.NewTextHandler(logs, nil)))
	if beat.count() != 1 || !strings.Contains(logs.String(), "agency check heartbeat not sent") || !strings.Contains(logs.String(), "status 503") {
		t.Errorf("beats = %d, logs = %s", beat.count(), logs)
	}
}

func TestEnqueueAgencyChecksBeatWithoutHeartbeatDoesNothing(t *testing.T) {
	logs := &strings.Builder{}
	w := &EnqueueAgencyChecksWorker{}
	w.beat(t.Context(), slog.New(slog.NewTextHandler(logs, nil)))
	if logs.Len() != 0 {
		t.Errorf("logs = %s, want none", logs)
	}
}
