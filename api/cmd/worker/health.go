package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const healthTimeout = 2 * time.Second

type health struct {
	ping    func(context.Context) error
	stopped <-chan struct{}
	logger  *slog.Logger
}

type healthReport struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

func (h health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/healthz" {
		http.NotFound(w, r)
		return
	}
	status, err := http.StatusOK, h.check(r.Context())
	report := healthReport{Status: "ok", Version: version}
	if err != nil {
		h.logger.WarnContext(r.Context(), "worker health check failed", "error", err)
		status, report.Status = http.StatusServiceUnavailable, "degraded"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(report)
}

func (h health) check(ctx context.Context) error {
	select {
	case <-h.stopped:
		return errors.New("the job client has stopped")
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	return h.ping(ctx)
}

func serveHealth(port string, h health) (stop func(context.Context) error, err error) {
	l, err := net.Listen("tcp", net.JoinHostPort("", port))
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	return srv.Shutdown, nil
}
