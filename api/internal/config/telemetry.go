package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

type Telemetry struct {
	Endpoint string
}

func (t Telemetry) Enabled() bool { return t.Endpoint != "" }

func loadTelemetry() (Telemetry, error) {
	raw := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if raw == "" {
		return Telemetry{}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return Telemetry{}, errors.New("OTEL_EXPORTER_OTLP_ENDPOINT must be an http or https URL without a query or fragment")
	}
	return Telemetry{Endpoint: strings.TrimRight(raw, "/")}, nil
}
