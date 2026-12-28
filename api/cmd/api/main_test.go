package main

import (
	"strings"
	"testing"
)

const unreachableDatabaseURL = "postgres://127.0.0.1:1/civic?sslmode=disable&connect_timeout=1"

func TestRunRequiresConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if err := run(t.Context()); err == nil {
		t.Fatal("expected an error when DATABASE_URL is unset")
	}
}

func TestRunInitialisesFeatureFlags(t *testing.T) {
	t.Setenv("DATABASE_URL", unreachableDatabaseURL)
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("POSTHOG_API_KEY", "phc_test")
	t.Setenv("POSTHOG_HOST", "://not-a-url")
	err := run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "feature flags") {
		t.Fatalf("run() = %v, want a feature flags error", err)
	}
}

func TestRunRefusesAMalformedStripeKey(t *testing.T) {
	t.Setenv("DATABASE_URL", unreachableDatabaseURL)
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("PUBLIC_WEB_URL", "https://civic.example")
	t.Setenv("STRIPE_SECRET_KEY", "pk_test_FAKE")
	t.Setenv("STRIPE_PRICE_ID", "price_FAKE")
	err := run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "STRIPE_SECRET_KEY is a publishable key") {
		t.Fatalf("run() = %v, want the Stripe key error before the database", err)
	}
}

func TestRunRefusesIncompleteStorage(t *testing.T) {
	t.Setenv("DATABASE_URL", unreachableDatabaseURL)
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("STORAGE_ENDPOINT", "https://storage.example.com")
	t.Setenv("STORAGE_BUCKET", "audio")
	t.Setenv("STORAGE_ACCESS_KEY_ID", "")
	t.Setenv("STORAGE_SECRET_ACCESS_KEY", "")
	err := run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "STORAGE_ACCESS_KEY_ID") {
		t.Fatalf("run() = %v, want the storage settings error before the database", err)
	}
}

func TestRunFailsWhenDatabaseUnreachable(t *testing.T) {
	t.Setenv("DATABASE_URL", unreachableDatabaseURL)
	t.Setenv("LOG_LEVEL", "error")
	if err := run(t.Context()); err == nil {
		t.Fatal("expected an error when the database is unreachable")
	}
}
