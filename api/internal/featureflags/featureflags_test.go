package featureflags

import (
	"log/slog"
	"testing"

	"github.com/open-feature/go-sdk/openfeature"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

func initFlags(t *testing.T, cfg config.FeatureFlags, opts ...Option) {
	t.Helper()
	shutdown, err := Init(t.Context(), cfg, slog.New(slog.DiscardHandler), opts...)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(shutdown)
}

func TestUnknownFlagIsOff(t *testing.T) {
	initFlags(t, config.FeatureFlags{})

	if Enabled(t.Context(), Key{"never-defined"}) {
		t.Error("an unknown flag evaluated to on")
	}
}

func TestListedFlagsAreOn(t *testing.T) {
	initFlags(t, config.FeatureFlags{On: []string{"new-search", "digest-emails"}})

	for _, flag := range []Key{{"new-search"}, {"digest-emails"}} {
		if !Enabled(t.Context(), flag) {
			t.Errorf("%s evaluated to off", flag)
		}
	}
	if Enabled(t.Context(), Key{"beta-map"}) {
		t.Error("an unlisted flag evaluated to on")
	}
}

func TestWildcardTurnsEveryFlagOn(t *testing.T) {
	initFlags(t, config.FeatureFlags{On: []string{"*"}})

	for _, flag := range []Key{{"new-search"}, {"anything-at-all"}} {
		if !Enabled(t.Context(), flag) {
			t.Errorf("%s evaluated to off with the wildcard set", flag)
		}
	}
}

func TestWithIdentitySetsTheTargetingKey(t *testing.T) {
	ctx := WithIdentity(t.Context(), "user_01")
	if got := openfeature.TransactionContext(ctx).TargetingKey(); got != "user_01" {
		t.Errorf("targeting key = %q, want user_01", got)
	}
	if got := WithIdentity(t.Context(), ""); got != t.Context() {
		t.Error("an empty identity changed the context")
	}
}

func TestAnonymousDropsTheTargetingKey(t *testing.T) {
	ctx := Anonymous(WithIdentity(t.Context(), "user_01"))
	if got := openfeature.TransactionContext(ctx).TargetingKey(); got != "" {
		t.Errorf("targeting key = %q, want none", got)
	}
}
