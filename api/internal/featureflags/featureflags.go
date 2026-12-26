package featureflags

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/open-feature/go-sdk/openfeature"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

type Func func(ctx context.Context, flag Key) bool

type Option func(*options)

type options struct {
	lastKnown LastKnownStore
}

func WithLastKnown(store LastKnownStore) Option {
	return func(o *options) { o.lastKnown = store }
}

func Init(ctx context.Context, cfg config.FeatureFlags, logger *slog.Logger, opts ...Option) (func(), error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	provider, err := newProvider(ctx, cfg, logger, o)
	if err != nil {
		return nil, fmt.Errorf("feature flags: %w", err)
	}
	if err := openfeature.SetProviderWithContextAndWait(ctx, provider); err != nil {
		return nil, fmt.Errorf("feature flags: %w", err)
	}
	logger.InfoContext(ctx, "feature flags ready", "provider", provider.Metadata().Name)
	return openfeature.Shutdown, nil
}

func Enabled(ctx context.Context, flag Key) bool {
	return openfeature.NewDefaultClient().Boolean(ctx, flag.name, false, openfeature.EvaluationContext{})
}

func WithIdentity(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return openfeature.MergeTransactionContext(ctx, openfeature.NewEvaluationContext(id, nil))
}

func Anonymous(ctx context.Context) context.Context {
	return openfeature.WithTransactionContext(ctx, openfeature.EvaluationContext{})
}

func newProvider(ctx context.Context, cfg config.FeatureFlags, logger *slog.Logger, o options) (openfeature.FeatureProvider, error) {
	if cfg.PostHogKey.IsSet() {
		p, err := newPostHogProvider(cfg, logger)
		if err != nil {
			return nil, err
		}
		if o.lastKnown != nil {
			p.lastKnown.attach(ctx, o.lastKnown)
		}
		return p, nil
	}
	return newStaticProvider(cfg.On), nil
}
