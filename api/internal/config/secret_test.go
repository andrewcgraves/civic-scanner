package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
)

func TestKeysNeverPrint(t *testing.T) {
	webhookKey := "WEBHOOKCURRENTKEYMARKER000000000"
	previousWebhookKey := "WEBHOOKPREVIOUSKEYMARKER00000000"
	keys := map[string]string{
		"ANTHROPIC_API_KEY":           "ANTHROPICKEYMARKER",
		"AI_GATEWAY_API_KEY":          "GATEWAYKEYMARKER",
		"FIRECRAWL_API_KEY":           "FIRECRAWLKEYMARKER",
		"STORAGE_SECRET_ACCESS_KEY":   "STORAGEKEYMARKER",
		"POSTHOG_API_KEY":             "POSTHOGKEYMARKER",
		"STRIPE_SECRET_KEY":           testStripeKey,
		"STRIPE_WEBHOOK_SECRET":       "whsec_" + fakeMarker,
		"WEBHOOK_SECRET_KEY":          base64.StdEncoding.EncodeToString([]byte(webhookKey)),
		"WEBHOOK_SECRET_KEY_PREVIOUS": base64.StdEncoding.EncodeToString([]byte(previousWebhookKey)),
	}
	needles := []string{webhookKey, previousWebhookKey}
	for _, value := range keys {
		needles = append(needles, value)
	}
	llmKeys := map[string]string{LLMGateway: "AI_GATEWAY_API_KEY", LLMAnthropic: "ANTHROPIC_API_KEY"}

	for provider, llmKey := range llmKeys {
		t.Run(provider, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/test")
			t.Setenv("LLM_PROVIDER", provider)
			t.Setenv("STORAGE_ENDPOINT", "https://storage.example.com")
			t.Setenv("STORAGE_BUCKET", "audio")
			t.Setenv("STORAGE_ACCESS_KEY_ID", "access")
			t.Setenv("STRIPE_PRICE_ID", testStripePrice)
			t.Setenv("PUBLIC_WEB_URL", "https://civic.example.com")
			for name, value := range keys {
				t.Setenv(name, value)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.LLM.APIKey.Reveal() != keys[llmKey] {
				t.Fatalf("LLM key was not loaded from %s", llmKey)
			}
			for name, secret := range map[string]Secret{
				"transcription":  cfg.Transcription.APIKey,
				"firecrawl":      cfg.Fetch.FirecrawlAPIKey,
				"storage":        cfg.Storage.SecretAccessKey,
				"posthog":        cfg.FeatureFlags.PostHogKey,
				"stripe":         cfg.Stripe.SecretKey,
				"stripe webhook": cfg.Stripe.WebhookSecret,
				"webhook":        cfg.Webhooks.SecretKey,
				"previous":       cfg.Webhooks.PreviousKey,
			} {
				if !secret.IsSet() {
					t.Fatalf("%s key was not loaded", name)
				}
			}

			for name, value := range configStructs(cfg) {
				for _, out := range renderings(t, name, value) {
					for _, needle := range needles {
						if strings.Contains(out, needle) {
							t.Errorf("%s printed a key: %s", name, out)
						}
					}
				}
			}
		})
	}
}

func configStructs(cfg Config) map[string]any {
	structs := map[string]any{"Config": cfg}
	v := reflect.ValueOf(cfg)
	for i := range v.NumField() {
		if field := v.Field(i); field.Kind() == reflect.Struct {
			structs[v.Type().Field(i).Name] = field.Interface()
		}
	}
	return structs
}

func renderings(t *testing.T, name string, value any) []string {
	t.Helper()
	var outputs []string
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		outputs = append(outputs, fmt.Sprintf(format, value))
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	outputs = append(outputs, string(encoded))
	var jsonLog, textLog bytes.Buffer
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).InfoContext(t.Context(), "config", name, value)
	slog.New(slog.NewTextHandler(&textLog, nil)).InfoContext(t.Context(), "config", name, value)
	return append(outputs, jsonLog.String(), textLog.String())
}
