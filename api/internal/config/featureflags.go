package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type FeatureFlags struct {
	PostHogKey      Secret
	PostHogHost     string
	PostHogTimeout  time.Duration
	PostHogCacheTTL time.Duration
	On              []string
}

func loadFeatureFlags() (FeatureFlags, error) {
	timeout, err := time.ParseDuration(envOr("POSTHOG_FLAG_TIMEOUT", "1s"))
	if err == nil && timeout <= 0 {
		err = errors.New("must be positive")
	}
	if err != nil {
		return FeatureFlags{}, fmt.Errorf("POSTHOG_FLAG_TIMEOUT: %w", err)
	}
	cacheTTL, err := time.ParseDuration(envOr("POSTHOG_FLAG_CACHE_TTL", "30s"))
	if err == nil && cacheTTL < 0 {
		err = errors.New("must not be negative")
	}
	if err != nil {
		return FeatureFlags{}, fmt.Errorf("POSTHOG_FLAG_CACHE_TTL: %w", err)
	}
	return FeatureFlags{
		PostHogKey:      NewSecret(os.Getenv("POSTHOG_API_KEY")),
		PostHogHost:     os.Getenv("POSTHOG_HOST"),
		PostHogTimeout:  timeout,
		PostHogCacheTTL: cacheTTL,
		On:              splitList(os.Getenv("FEATURE_FLAGS")),
	}, nil
}

func splitList(s string) []string {
	var items []string
	for item := range strings.SplitSeq(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}
