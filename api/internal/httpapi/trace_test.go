package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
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
	router := NewRouter(NewHandler(fakeStore{}, logger, "test"), logger)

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
	router := NewRouter(NewHandler(fakeStore{}, logger, "test"), logger)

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
