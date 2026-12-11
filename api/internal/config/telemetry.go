package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

type Telemetry struct {
	Endpoint string
	Traces   bool
	Metrics  bool
}

func (t Telemetry) Enabled() bool { return t.Endpoint != "" && (t.Traces || t.Metrics) }

func loadTelemetry() (Telemetry, error) {
	traces, err := otlpExporter("OTEL_TRACES_EXPORTER")
	if err != nil {
		return Telemetry{}, err
	}
	metrics, err := otlpExporter("OTEL_METRICS_EXPORTER")
	if err != nil {
		return Telemetry{}, err
	}
	raw := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if raw == "" {
		return Telemetry{}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return Telemetry{}, errors.New("OTEL_EXPORTER_OTLP_ENDPOINT must be an http or https URL without a query or fragment")
	}
	return Telemetry{Endpoint: strings.TrimRight(raw, "/"), Traces: traces, Metrics: metrics}, nil
}

func otlpExporter(name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "", "otlp":
		return true, nil
	case "none":
		return false, nil
	}
	return false, errors.New(name + " must be otlp or none")
}
