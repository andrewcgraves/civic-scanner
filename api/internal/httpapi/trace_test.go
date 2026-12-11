package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"
	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry"
	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry/telemetrytest"
)

func requestLog(t *testing.T, logs *bytes.Buffer) map[string]any {
	t.Helper()
	for line := range strings.Lines(logs.String()) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["msg"] == "http request" {
			return entry
		}
	}
	t.Fatalf("no request log line in %s", logs)
	return nil
}

func TestRequestsAreNotTracedWhenTelemetryIsOff(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	router := spectest.Checked(t, NewRouter(NewHandler(fakeStore{}, logger, "test"), logger))

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/healthz", nil))

	if entry := requestLog(t, &logs); entry["trace_id"] != nil || entry["request_id"] == "" {
		t.Errorf("request log = %v, want a request id and no trace id", entry)
	}
}

func TestEachRequestGetsAServerSpanNamedByItsRoute(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	router := spectest.Checked(t, NewRouter(NewHandler(fakeStore{}, logger, "test"), logger))

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/meetings/not-a-uuid", nil))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nowhere", nil))

	ended := spans.Ended()
	if len(ended) != 2 {
		t.Fatalf("spans = %d, want 2", len(ended))
	}
	if got := ended[0].Name(); got != "GET /v1/meetings/{id}" {
		t.Errorf("span name = %q, want the route pattern", got)
	}
	if !slices.Contains(ended[0].Attributes(), attribute.String("http.route", "/v1/meetings/{id}")) {
		t.Errorf("attributes = %v, want http.route", ended[0].Attributes())
	}
	if got := ended[1].Name(); got != "GET" {
		t.Errorf("unrouted span name = %q, want the method alone", got)
	}
	if entry := requestLog(t, &logs); entry["trace_id"] != ended[0].SpanContext().TraceID().String() {
		t.Errorf("request log = %v, want trace id %s", entry, ended[0].SpanContext().TraceID())
	}
}

func TestExportedRequestSpansLeaveOutTheClientAndTheQuery(t *testing.T) {
	t.Cleanup(func() {
		otel.SetTracerProvider(noop.NewTracerProvider())
		otel.SetMeterProvider(metricnoop.NewMeterProvider())
	})
	collector := telemetrytest.NewCollector(t)
	logger := slog.New(slog.DiscardHandler)
	stop, err := telemetry.Start(context.Background(), config.Telemetry{Endpoint: collector.URL(), Traces: true, Metrics: true}, "civic-scanner-test", "v1", logger)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/meetings/not-a-uuid?q=query-needle", nil)
	req.Header.Set("User-Agent", "agent-needle")
	req.Header.Set("X-Forwarded-For", "203.0.113.77")
	req.RemoteAddr = "198.51.100.88:4321"

	spectest.Checked(t, NewRouter(NewHandler(fakeStore{}, logger, "test"), logger)).ServeHTTP(httptest.NewRecorder(), req)
	stop()

	keys := collector.AttributeKeys("GET /v1/meetings/{id}")
	for _, want := range []string{"http.route", "http.request.method", "http.response.status_code"} {
		if !slices.Contains(keys, want) {
			t.Errorf("span attributes = %v, want %s", keys, want)
		}
	}
	for _, unwanted := range []string{"client.address", "network.peer.address", "network.peer.port", "user_agent.original", "url.query"} {
		if slices.Contains(keys, unwanted) {
			t.Errorf("span attributes = %v, want no %s", keys, unwanted)
		}
	}
	received := collector.Received()
	for _, needle := range []string{"query-needle", "agent-needle", "203.0.113.77", "198.51.100.88"} {
		if bytes.Contains(received, []byte(needle)) {
			t.Errorf("the collector received %q", needle)
		}
	}
}
