package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestAPIKeysNeverPrint(t *testing.T) {
	keys := map[string]string{
		"ANTHROPIC_API_KEY":         "ANTHROPICKEYMARKER",
		"AI_GATEWAY_API_KEY":        "GATEWAYKEYMARKER",
		"FIRECRAWL_API_KEY":         "FIRECRAWLKEYMARKER",
		"STORAGE_SECRET_ACCESS_KEY": "STORAGEKEYMARKER",
		"POSTHOG_API_KEY":           "POSTHOGKEYMARKER",
	}
	for _, provider := range []string{LLMGateway, LLMAnthropic} {
		t.Run(provider, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/test")
			t.Setenv("LLM_PROVIDER", provider)
			t.Setenv("STORAGE_ENDPOINT", "https://storage.example.com")
			t.Setenv("STORAGE_BUCKET", "audio")
			t.Setenv("STORAGE_ACCESS_KEY_ID", "access")
			for name, value := range keys {
				t.Setenv(name, value)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			structs := map[string]any{
				"config":        cfg,
				"llm":           cfg.LLM,
				"storage":       cfg.Storage,
				"fetch":         cfg.Fetch,
				"featureFlags":  cfg.FeatureFlags,
				"transcription": cfg.Transcription,
			}
			var outputs []string
			for name, value := range structs {
				for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
					outputs = append(outputs, name+": "+fmt.Sprintf(format, value))
				}
				encoded, err := json.Marshal(value)
				if err != nil {
					t.Fatalf("marshal %s: %v", name, err)
				}
				outputs = append(outputs, name+": "+string(encoded))
				for handlerName, handler := range map[string]func(*bytes.Buffer) slog.Handler{
					"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
					"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
				} {
					var buf bytes.Buffer
					slog.New(handler(&buf)).Info("config", name, value)
					outputs = append(outputs, name+" "+handlerName+": "+buf.String())
				}
			}

			for _, out := range outputs {
				for name, value := range keys {
					if strings.Contains(out, value) {
						t.Errorf("printed %s: %s", name, out)
					}
				}
			}
		})
	}
}
