package config

import (
	"strings"
	"testing"
)

func TestLoadQueueAlertsUnset(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("QUEUE_ALERT_URL", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.QueueAlerts.URL.IsSet() {
		t.Errorf("QueueAlerts.URL set with QUEUE_ALERT_URL empty")
	}
}

func TestLoadQueueAlertsURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for _, value := range []string{"https://hooks.slack.com/services/T0/B0/secret-token", "http://alerts.internal:8080/river?team=ops"} {
		t.Setenv("QUEUE_ALERT_URL", " "+value+" ")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load(%s): %v", value, err)
		}
		if got := cfg.QueueAlerts.URL.Reveal(); got != value {
			t.Errorf("QUEUE_ALERT_URL=%s: URL = %q", value, got)
		}
		if printed := cfg.QueueAlerts.URL.String(); strings.Contains(printed, "secret-token") || strings.Contains(printed, "alerts.internal") {
			t.Errorf("URL prints its value: %s", printed)
		}
	}
}

func TestLoadQueueAlertsURLErrors(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for _, value := range []string{"hooks.example/secret-token", "ftp://hooks.example/secret-token", "https://", "https://hooks.example:0/secret-token", "https://hooks example/%zz"} {
		t.Setenv("QUEUE_ALERT_URL", value)
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "QUEUE_ALERT_URL") {
			t.Errorf("QUEUE_ALERT_URL=%s: error = %v, want one naming the variable", value, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret-token") {
			t.Errorf("QUEUE_ALERT_URL=%s: error repeats the URL: %v", value, err)
		}
	}
}
