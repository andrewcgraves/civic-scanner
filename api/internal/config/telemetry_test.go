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
		if cfg.Telemetry.Endpoint != want || cfg.Telemetry.Enabled() != (want != "") || want != "" && (!cfg.Telemetry.Traces || !cfg.Telemetry.Metrics) {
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

func TestLoadTelemetryHonoursTheStandardExporterSwitches(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")
	for _, tc := range []struct {
		traces, metrics     string
		wantTraces, wantMet bool
	}{
		{"", "", true, true},
		{"otlp", "OTLP", true, true},
		{"otlp", "none", true, false},
		{" None ", "", false, true},
		{"none", "none", false, false},
	} {
		t.Setenv("OTEL_TRACES_EXPORTER", tc.traces)
		t.Setenv("OTEL_METRICS_EXPORTER", tc.metrics)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("traces %q, metrics %q: %v", tc.traces, tc.metrics, err)
		}
		if got := cfg.Telemetry; got.Traces != tc.wantTraces || got.Metrics != tc.wantMet || got.Enabled() != (tc.wantTraces || tc.wantMet) {
			t.Errorf("traces %q, metrics %q: Telemetry = %+v, enabled %v", tc.traces, tc.metrics, got, got.Enabled())
		}
	}
}

func TestLoadTelemetryRefusesAnExporterItCannotRun(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for _, name := range []string{"OTEL_TRACES_EXPORTER", "OTEL_METRICS_EXPORTER"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "prometheus")
			_, err := Load()
			if err == nil || err.Error() != name+" must be otlp or none" {
				t.Errorf("err = %v", err)
			}
		})
	}
}
