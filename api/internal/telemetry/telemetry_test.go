package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry"
	"github.com/andrewcgraves/civic-scanner/api/internal/telemetry/telemetrytest"
)

func resetGlobals(t *testing.T) {
	t.Cleanup(func() {
		otel.SetTracerProvider(tracenoop.NewTracerProvider())
		otel.SetMeterProvider(metricnoop.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})
}

func both(endpoint string) config.Telemetry {
	return config.Telemetry{Endpoint: endpoint, Traces: true, Metrics: true}
}

func emit(t *testing.T) {
	t.Helper()
	_, span := otel.Tracer("test").Start(context.Background(), "work")
	span.End()
	counter, err := otel.Meter("test").Int64Counter("work_count")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(context.Background(), 1)
}

func TestStartWithoutAnEndpointExportsNothing(t *testing.T) {
	resetGlobals(t)
	var logs bytes.Buffer

	stop, err := telemetry.Start(t.Context(), config.Telemetry{}, "test", "v1", slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(context.Background(), "work")
	span.End()
	stop()

	if span.SpanContext().IsValid() || span.IsRecording() {
		t.Error("a span was recorded with telemetry off")
	}
	if logs.Len() != 0 {
		t.Errorf("logs = %s, want nothing", logs.String())
	}
}

func TestStartExportsSpansAndMetricsAndFlushesOnStop(t *testing.T) {
	resetGlobals(t)
	collector := telemetrytest.NewCollector(t)
	var logs bytes.Buffer

	stop, err := telemetry.Start(t.Context(), both(collector.URL()+"/otlp"), "civic-scanner-test", "abc123", slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(context.Background(), "work")
	span.End()
	counter, err := otel.Meter("test").Int64Counter("work_count")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(context.Background(), 1)
	if paths := collector.Paths(); len(paths) != 0 {
		t.Fatalf("exported before stop: %v", paths)
	}
	stop()

	if paths := collector.Paths(); !slices.Contains(paths, "/otlp/v1/traces") || !slices.Contains(paths, "/otlp/v1/metrics") {
		t.Errorf("collector paths = %v, want traces and metrics under the endpoint", paths)
	}
	if spans := collector.Spans(); !slices.Contains(spans, telemetrytest.Span{Service: "civic-scanner-test", Name: "work"}) {
		t.Errorf("spans = %v", spans)
	}
	if !strings.Contains(logs.String(), "telemetry exporting over OTLP") || strings.Contains(logs.String(), "not flushed") {
		t.Errorf("logs = %s", logs.String())
	}
}

func TestStopReportsAnUnreachableCollector(t *testing.T) {
	resetGlobals(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	var logs bytes.Buffer

	stop, err := telemetry.Start(t.Context(), both(srv.URL), "test", "v1", slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(context.Background(), "work")
	span.End()
	stop()

	if !strings.Contains(logs.String(), "telemetry not flushed") {
		t.Errorf("logs = %s, want a flush warning", logs.String())
	}
}

func TestStartExportsOnlyTheSignalsThatAreOn(t *testing.T) {
	for name, tc := range map[string]struct {
		traces, metrics bool
		want, unwanted  string
	}{
		"metrics off": {true, false, "/v1/traces", "/v1/metrics"},
		"traces off":  {false, true, "/v1/metrics", "/v1/traces"},
	} {
		t.Run(name, func(t *testing.T) {
			resetGlobals(t)
			collector := telemetrytest.NewCollector(t)

			stop, err := telemetry.Start(t.Context(), config.Telemetry{Endpoint: collector.URL(), Traces: tc.traces, Metrics: tc.metrics}, "test", "v1", slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}
			emit(t)
			stop()

			if paths := collector.Paths(); !slices.Contains(paths, tc.want) || slices.Contains(paths, tc.unwanted) {
				t.Errorf("collector paths = %v, want %s and no %s", paths, tc.want, tc.unwanted)
			}
		})
	}
}

func TestStartLogsEachSignalsExportFailureOnce(t *testing.T) {
	resetGlobals(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "refused", http.StatusBadRequest)
	}))
	defer srv.Close()
	var logs bytes.Buffer

	stop, err := telemetry.Start(t.Context(), both(srv.URL), "test", "v1", slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	tracer, ok := otel.GetTracerProvider().(*sdktrace.TracerProvider)
	meter, ok2 := otel.GetMeterProvider().(*sdkmetric.MeterProvider)
	if !ok || !ok2 {
		t.Fatal("Start did not install SDK providers")
	}
	for range 3 {
		emit(t)
		_ = tracer.ForceFlush(t.Context())
		_ = meter.ForceFlush(t.Context())
		otel.Handle(errors.New("an SDK error"))
	}
	stop()

	counts := map[string]int{}
	for line := range strings.Lines(logs.String()) {
		var entry struct{ Msg, Signal string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		counts[entry.Msg+"/"+entry.Signal]++
	}
	for _, key := range []string{"telemetry export failed/traces", "telemetry export failed/metrics", "telemetry error/"} {
		if counts[key] != 1 {
			t.Errorf("%s logged %d times, want once; logs:\n%s", key, counts[key], logs.String())
		}
	}
}

func TestStartJoinsAnIncomingW3CTrace(t *testing.T) {
	resetGlobals(t)
	collector := telemetrytest.NewCollector(t)
	stop, err := telemetry.Start(t.Context(), both(collector.URL()), "test", "v1", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	incoming := propagation.HeaderCarrier{"Traceparent": {"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}}

	_, span := otel.Tracer("test").Start(otel.GetTextMapPropagator().Extract(context.Background(), incoming), "work")
	span.End()

	if got := span.SpanContext().TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("trace id = %s, want the incoming trace", got)
	}
}
