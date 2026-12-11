package telemetry

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
)

var unexportedAttributes = []attribute.Key{
	semconv.ClientAddressKey,
	semconv.NetworkPeerAddressKey,
	semconv.NetworkPeerPortKey,
	semconv.UserAgentOriginalKey,
	semconv.URLQueryKey,
}

type failureLog struct {
	once   sync.Once
	logger *slog.Logger
	msg    string
	signal string
}

func newFailureLog(logger *slog.Logger, msg, signal string) *failureLog {
	return &failureLog{logger: logger, msg: msg, signal: signal}
}

func (f *failureLog) report(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	f.once.Do(func() {
		attrs := []any{"error", err, "note", "later failures are not logged"}
		if f.signal != "" {
			attrs = append(attrs, "signal", f.signal)
		}
		f.logger.WarnContext(ctx, f.msg, attrs...)
	})
	return reportedError{err}
}

type reportedError struct{ error }

func (e reportedError) Unwrap() error { return e.error }

type spanExporter struct {
	sdktrace.SpanExporter
	failures *failureLog
}

func (e spanExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	redacted := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, s := range spans {
		redacted[i] = redactedSpan{s}
	}
	return e.failures.report(ctx, e.SpanExporter.ExportSpans(ctx, redacted))
}

type redactedSpan struct {
	sdktrace.ReadOnlySpan
}

func (s redactedSpan) Attributes() []attribute.KeyValue {
	return slices.DeleteFunc(slices.Clone(s.ReadOnlySpan.Attributes()), func(kv attribute.KeyValue) bool {
		return slices.Contains(unexportedAttributes, kv.Key)
	})
}

type metricExporter struct {
	sdkmetric.Exporter
	failures *failureLog
}

func (e metricExporter) Export(ctx context.Context, rm *metricdata.ResourceMetrics) error {
	return e.failures.report(ctx, e.Exporter.Export(ctx, rm))
}
