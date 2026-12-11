package config

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestLoadWebhooks(t *testing.T) {
	key := bytes.Repeat([]byte{0xab}, WebhookSecretKeyBytes)
	encoded := base64.StdEncoding.EncodeToString(key)
	for name, tc := range map[string]struct {
		value      string
		configured bool
		problem    bool
	}{
		"unset":           {"", false, false},
		"valid":           {encoded, true, false},
		"padded":          {"  " + encoded + "\n", true, false},
		"too short":       {base64.StdEncoding.EncodeToString(key[:16]), false, true},
		"too long":        {base64.StdEncoding.EncodeToString(append(key, 1)), false, true},
		"not base64":      {"not base64 at all!", false, true},
		"url alphabet":    {base64.URLEncoding.EncodeToString(bytes.Repeat([]byte{0xff}, WebhookSecretKeyBytes)), false, true},
		"raw 32 byte key": {strings.Repeat("k", WebhookSecretKeyBytes), false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/test")
			t.Setenv("WEBHOOK_SECRET_KEY", tc.value)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			w := cfg.Webhooks
			if w.Configured() != tc.configured || (w.Problem != "") != tc.problem {
				t.Fatalf("configured %v, problem %q", w.Configured(), w.Problem)
			}
			if tc.configured && w.SecretKey.Reveal() != string(key) {
				t.Error("the key was not decoded")
			}
			if tc.problem && (w.SecretKey.IsSet() || strings.Contains(w.Problem, tc.value)) {
				t.Errorf("a refused key was kept or named in the problem: %q", w.Problem)
			}
		})
	}
}

func TestLoadWebhooksPreviousKey(t *testing.T) {
	current := bytes.Repeat([]byte{0xab}, WebhookSecretKeyBytes)
	previous := bytes.Repeat([]byte{0xcd}, WebhookSecretKeyBytes)
	encoded := base64.StdEncoding.EncodeToString
	for name, tc := range map[string]struct {
		current, previous string
		configured        bool
		problem           string
	}{
		"both":                    {encoded(current), encoded(previous), true, ""},
		"previous not base64":     {encoded(current), "not base64", false, "WEBHOOK_SECRET_KEY_PREVIOUS must be"},
		"previous too short":      {encoded(current), encoded(previous[:16]), false, "WEBHOOK_SECRET_KEY_PREVIOUS must be"},
		"previous without key":    {"", encoded(previous), false, "WEBHOOK_SECRET_KEY_PREVIOUS is set without WEBHOOK_SECRET_KEY"},
		"bad key, valid previous": {"short", encoded(previous), false, "WEBHOOK_SECRET_KEY must be"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/test")
			t.Setenv("WEBHOOK_SECRET_KEY", tc.current)
			t.Setenv("WEBHOOK_SECRET_KEY_PREVIOUS", tc.previous)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			w := cfg.Webhooks
			if w.Configured() != tc.configured || !strings.HasPrefix(w.Problem, tc.problem) || (tc.problem == "") != (w.Problem == "") {
				t.Fatalf("configured %v, problem %q", w.Configured(), w.Problem)
			}
			if tc.configured && (w.SecretKey.Reveal() != string(current) || w.PreviousKey.Reveal() != string(previous)) {
				t.Error("the keys were not decoded")
			}
			if tc.problem != "" && (w.SecretKey.IsSet() || w.PreviousKey.IsSet()) {
				t.Error("a refused configuration kept a key")
			}
		})
	}
}

func TestWebhookKeyNeverPrints(t *testing.T) {
	marker := "WEBHOOKKEYMARKER-0123456789abcde"
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("WEBHOOK_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte(marker)))
	t.Setenv("WEBHOOK_SECRET_KEY_PREVIOUS", base64.StdEncoding.EncodeToString([]byte(marker)))
	cfg, err := Load()
	if err != nil || !cfg.Webhooks.Configured() {
		t.Fatalf("Load: %v, configured %v", err, cfg.Webhooks.Configured())
	}
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).InfoContext(t.Context(), "config", "webhooks", cfg.Webhooks)
	for _, out := range []string{fmt.Sprintf("%v %+v %#v %s", cfg, cfg, cfg, cfg.Webhooks.SecretKey), logs.String()} {
		if strings.Contains(out, marker) {
			t.Errorf("the webhook key was printed: %s", out)
		}
	}
}
