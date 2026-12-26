package featureflags

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

var operationalFlags = []Key{
	CheckAgencies,
	AgendaChanges,
	DownloadAudio,
	AudioRetention,
	Transcribe,
	SummarizeAgendas,
	SummarizeTranscripts,
}

const lastKnownWriteTimeout = 2 * time.Second

type LastKnownStore interface {
	LastKnownFlags(ctx context.Context) (map[string]bool, error)
	SaveLastKnownFlag(ctx context.Context, flag string, enabled bool) error
}

func operational(flag string) bool {
	return slices.ContainsFunc(operationalFlags, func(k Key) bool { return k.name == flag })
}

type lastKnown struct {
	logger *slog.Logger
	store  LastKnownStore
	write  sync.Mutex

	mu     sync.Mutex
	values map[string]bool
	saved  map[string]bool
}

func newLastKnown(logger *slog.Logger) *lastKnown {
	return &lastKnown{logger: logger, values: map[string]bool{}, saved: map[string]bool{}}
}

func (l *lastKnown) attach(ctx context.Context, store LastKnownStore) {
	l.store = store
	values, err := store.LastKnownFlags(ctx)
	if err != nil {
		l.logger.WarnContext(ctx, "operational feature flags: last known values not loaded", "error", err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for flag, enabled := range values {
		if operational(flag) {
			l.values[flag] = enabled
			l.saved[flag] = enabled
		}
	}
}

func (l *lastKnown) get(flag string) (bool, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	enabled, ok := l.values[flag]
	return enabled, ok
}

func (l *lastKnown) record(ctx context.Context, flag string, enabled bool) {
	l.mu.Lock()
	l.values[flag] = enabled
	unsaved := l.unsavedLocked(flag)
	l.mu.Unlock()
	if l.store == nil || !unsaved {
		return
	}

	l.write.Lock()
	defer l.write.Unlock()
	l.mu.Lock()
	enabled, unsaved = l.values[flag], l.unsavedLocked(flag)
	l.mu.Unlock()
	if !unsaved {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lastKnownWriteTimeout)
	defer cancel()
	if err := l.store.SaveLastKnownFlag(writeCtx, flag, enabled); err != nil {
		l.logger.WarnContext(ctx, "operational feature flag value not saved", "flag", flag, "enabled", enabled, "error", err)
		return
	}
	l.mu.Lock()
	l.saved[flag] = enabled
	l.mu.Unlock()
}

func (l *lastKnown) unsavedLocked(flag string) bool {
	saved, ok := l.saved[flag]
	return !ok || saved != l.values[flag]
}

type health struct {
	logger *slog.Logger

	mu       sync.Mutex
	degraded bool
}

func (h *health) observe(err error) {
	h.mu.Lock()
	changed := h.degraded != (err != nil)
	h.degraded = err != nil
	h.mu.Unlock()
	if !changed {
		return
	}
	ctx := context.Background()
	if err != nil {
		h.logger.WarnContext(ctx, "feature flags degraded: PostHog unreachable, operational flags keep their last known value and rollout flags go off after the grace period",
			"error", err, "operational_flags", operationalFlags)
		return
	}
	h.logger.WarnContext(ctx, "feature flags recovered: PostHog reachable again")
}
