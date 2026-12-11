package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

const FlushTimeout = 5 * time.Second

func Start(ctx context.Context, cfg config.Telemetry, service, version string, logger *slog.Logger) (stop func(), err error) {
	if !cfg.Enabled() {
		return func() {}, nil
	}
	res := resource.NewSchemaless(semconv.ServiceName(service), semconv.ServiceVersion(version))
	var shutdowns []func(context.Context) error
	if cfg.Traces {
		exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(cfg.Endpoint+"/v1/traces"))
		if err != nil {
			return nil, fmt.Errorf("telemetry: trace exporter: %w", err)
		}
		provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(spanExporter{exporter, newFailureLog(logger, "telemetry export failed", "traces")}), sdktrace.WithResource(res))
		otel.SetTracerProvider(provider)
		shutdowns = append(shutdowns, provider.Shutdown)
	}
	if cfg.Metrics {
		exporter, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpointURL(cfg.Endpoint+"/v1/metrics"))
		if err != nil {
			return nil, errors.Join(fmt.Errorf("telemetry: metric exporter: %w", err), shutdownAll(ctx, shutdowns))
		}
		reader := sdkmetric.NewPeriodicReader(metricExporter{exporter, newFailureLog(logger, "telemetry export failed", "metrics")})
		provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithResource(res))
		otel.SetMeterProvider(provider)
		shutdowns = append(shutdowns, provider.Shutdown)
	}
	otel.SetTextMapPropagator(propagation.TraceContext{})
	other := newFailureLog(logger, "telemetry error", "")
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		if !errors.As(err, new(reportedError)) {
			_ = other.report(context.WithoutCancel(ctx), err)
		}
	}))
	logger.InfoContext(ctx, "telemetry exporting over OTLP", "traces", cfg.Traces, "metrics", cfg.Metrics)
	return func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), FlushTimeout)
		defer cancel()
		if err := shutdownAll(flushCtx, shutdowns); err != nil {
			logger.WarnContext(ctx, "telemetry not flushed", "error", err)
		}
	}, nil
}

func shutdownAll(ctx context.Context, shutdowns []func(context.Context) error) error {
	errs := make([]error, 0, len(shutdowns))
	for _, shutdown := range shutdowns {
		errs = append(errs, shutdown(ctx))
	}
	return errors.Join(errs...)
}
