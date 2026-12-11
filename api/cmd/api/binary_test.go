package main

import (
	"strings"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/testbin"
)

func TestBinaryExitsWithErrorOnBadConfig(t *testing.T) {
	cmd := testbin.Command(t, testbin.Build(t), []string{"DATABASE_URL="})
	var stderr strings.Builder
	cmd.Stderr = &stderr

	if code := testbin.ExitCode(t, cmd.Run()); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if want := "api: DATABASE_URL is required\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestBinaryExitsOnInvalidBilling(t *testing.T) {
	cmd := testbin.Command(t, testbin.Build(t), []string{
		"DATABASE_URL=postgres://127.0.0.1:1/civic?sslmode=disable&connect_timeout=1",
		"PUBLIC_WEB_URL=http://civic.example",
		"STRIPE_SECRET_KEY=sk_live_FAKEFAKE",
		"STRIPE_PRICE_ID=price_FAKE",
	})
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if code := testbin.ExitCode(t, cmd.Run()); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if want := "api: PUBLIC_WEB_URL must be an https URL when STRIPE_SECRET_KEY is a live key\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
	if strings.Contains(stdout.String()+stderr.String(), "FAKEFAKE") {
		t.Errorf("the key was printed: %s %s", stdout.String(), stderr.String())
	}
}
