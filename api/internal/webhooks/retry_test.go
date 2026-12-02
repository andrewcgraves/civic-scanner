package webhooks_test

import (
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

func TestRetryDelaySpansADay(t *testing.T) {
	want := []time.Duration{time.Minute, 4 * time.Minute, 16 * time.Minute, 64 * time.Minute, 256 * time.Minute, 9 * time.Hour, 9 * time.Hour}
	if len(want) != webhooks.MaxAttempts-1 {
		t.Fatalf("schedule has %d retries, attempts %d", len(want), webhooks.MaxAttempts)
	}
	var total time.Duration
	for i, d := range want {
		if got := webhooks.RetryDelay(i+1, 0.5); got != d {
			t.Errorf("retry after failure %d = %v, want %v", i+1, got, d)
		}
		total += d
	}
	if total < 22*time.Hour || total > 26*time.Hour {
		t.Errorf("retries span %v, want about a day", total)
	}
	if got := webhooks.RetryDelay(40, 0.5); got != 9*time.Hour {
		t.Errorf("a late retry = %v, want the cap", got)
	}
	if lo, hi := webhooks.RetryDelay(3, 0), webhooks.RetryDelay(3, 1); lo != 16*time.Minute-96*time.Second || hi != 16*time.Minute+96*time.Second {
		t.Errorf("jitter bounds = %v, %v", lo, hi)
	}
}
