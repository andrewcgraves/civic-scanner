package config

import (
	"strings"
	"testing"
)

func TestLoadTelemetry(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for value, want := range map[string]string{
		"":                               "",
		"  ":                             "",
		"http://localhost:4318":          "http://localhost:4318",
		" https://otlp.example.com/ ":    "https://otlp.example.com",
		"https://otlp.example.com/otlp/": "https://otlp.example.com/otlp",
	} {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", value)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("OTEL_EXPORTER_OTLP_ENDPOINT=%q: %v", value, err)
		}
		if cfg.Telemetry.Endpoint != want || cfg.Telemetry.Enabled() != (want != "") {
			t.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT=%q: Telemetry = %+v, enabled %v", value, cfg.Telemetry, cfg.Telemetry.Enabled())
		}
	}
}

func TestLoadTelemetryRefusesAnInvalidEndpoint(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for _, value := range []string{"localhost:4318", "grpc://collector:4317", "http://", "https://otlp.example.com?key=secret", "https://otlp.example.com#x", "http://%zz"} {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", value)
		_, err := Load()
		if err == nil || !strings.HasPrefix(err.Error(), "OTEL_EXPORTER_OTLP_ENDPOINT must be") || strings.Contains(err.Error(), "secret") {
			t.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT=%q: err = %v", value, err)
		}
	}
}
