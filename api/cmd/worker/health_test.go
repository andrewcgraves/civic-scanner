package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func checkHealth(t *testing.T, h health, path string) (int, healthReport) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var report healthReport
	if rec.Code != http.StatusNotFound {
		if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
			t.Fatalf("body %q: %v", rec.Body.String(), err)
		}
		if rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("headers = %v", rec.Header())
		}
	}
	return rec.Code, report
}

func TestWorkerHealth(t *testing.T) {
	running, stopped := make(chan struct{}), make(chan struct{})
	close(stopped)
	pinged := 0
	ok := func(context.Context) error { pinged++; return nil }
	down := func(context.Context) error { return errors.New("connection refused") }
	quiet := slog.New(slog.DiscardHandler)

	for name, tc := range map[string]struct {
		h      health
		code   int
		status string
	}{
		"healthy":          {health{ping: ok, stopped: running, logger: quiet}, http.StatusOK, "ok"},
		"database down":    {health{ping: down, stopped: running, logger: quiet}, http.StatusServiceUnavailable, "degraded"},
		"job client ended": {health{ping: ok, stopped: stopped, logger: quiet}, http.StatusServiceUnavailable, "degraded"},
	} {
		pinged = 0
		code, report := checkHealth(t, tc.h, "/healthz")
		if code != tc.code || report.Status != tc.status || report.Version != version {
			t.Errorf("%s: %d %+v, want %d %q", name, code, report, tc.code, tc.status)
		}
		if name == "job client ended" && pinged != 0 {
			t.Errorf("%s: pinged the database after the job client stopped", name)
		}
	}
	if code, _ := checkHealth(t, health{ping: ok, stopped: running, logger: quiet}, "/"); code != http.StatusNotFound {
		t.Errorf("GET / = %d, want 404", code)
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestServeHealthListensUntilStopped(t *testing.T) {
	port := freePort(t)
	stop, err := serveHealth(port, health{ping: func(context.Context) error { return nil }, stopped: make(chan struct{}), logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	url := "http://127.0.0.1:" + port + "/healthz"
	if code, err := getStatus(t, url); err != nil || code != http.StatusOK {
		t.Errorf("GET %s = %d, %v", url, code, err)
	}
	if _, err := serveHealth(port, health{}); err == nil {
		t.Error("a second listener on the same port did not fail")
	}
	if err := stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := getStatus(t, url); err == nil {
		t.Error("the health listener still answers after stop")
	}
}

func getStatus(t *testing.T, url string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}
