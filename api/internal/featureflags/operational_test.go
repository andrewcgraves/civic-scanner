package featureflags

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryStore struct {
	mu      sync.Mutex
	values  map[string]bool
	saves   int
	loadErr error
	saveErr error
}

func newMemoryStore(values map[string]bool) *memoryStore {
	if values == nil {
		values = map[string]bool{}
	}
	return &memoryStore{values: values}
}

func (s *memoryStore) LastKnownFlags(context.Context) (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	return maps.Clone(s.values), nil
}

func (s *memoryStore) SaveLastKnownFlag(_ context.Context, flag string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	s.saves++
	s.values[flag] = enabled
	return nil
}

func (s *memoryStore) get(flag string) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	enabled, ok := s.values[flag]
	return enabled, ok
}

func (s *memoryStore) saveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saves
}

func unreachablePostHogURL() string {
	srv := httptest.NewServer(nil)
	srv.Close()
	return srv.URL
}

func TestOperationalFlagsAreTheIngestSwitches(t *testing.T) {
	var ingest []string
	for key := range goKeys(t) {
		if strings.HasPrefix(key, "ingest-") {
			ingest = append(ingest, key)
		}
	}
	var listed []string
	for _, k := range operationalFlags {
		listed = append(listed, k.name)
	}
	slices.Sort(ingest)
	slices.Sort(listed)
	if !slices.Equal(ingest, listed) {
		t.Errorf("operational flags = %q, want the ingest switches %q", listed, ingest)
	}
}

func TestOperationalFlagKeepsItsValuePastTheGracePeriodWhileRolloutFlagsGoOff(t *testing.T) {
	fake := newCountingPostHog(t, map[string]bool{CheckAgencies.name: true, "new-search": true})
	clock := newFakeClock()
	p := newCachedProvider(t, fake.srv.URL, testCacheTTL, clock)

	if !enabledFor(t.Context(), p, CheckAgencies.name, "") || !enabledFor(t.Context(), p, "new-search", "") {
		t.Fatal("flags that are on in PostHog evaluated to off")
	}
	fake.failing.Store(true)
	clock.Advance(staleGraceMultiple*testCacheTTL + time.Second)

	if !enabledFor(t.Context(), p, CheckAgencies.name, "") {
		t.Error("an operational flag went off while PostHog was unreachable")
	}
	if enabledFor(t.Context(), p, "new-search", "") {
		t.Error("a rollout flag stayed on past the grace period while PostHog was unreachable")
	}
}

func TestTurningAnOperationalFlagOffTakesEffectWithinTheCacheInterval(t *testing.T) {
	fake := newCountingPostHog(t, map[string]bool{Transcribe.name: true})
	clock := newFakeClock()
	p := newCachedProvider(t, fake.srv.URL, testCacheTTL, clock)

	if !enabledFor(t.Context(), p, Transcribe.name, "") {
		t.Fatal("ingest-transcribe evaluated to off")
	}
	fake.set(Transcribe.name, false)
	clock.Advance(testCacheTTL)
	if enabledFor(t.Context(), p, Transcribe.name, "") {
		t.Error("ingest-transcribe stayed on a cache interval after it was turned off in PostHog")
	}

	fake.failing.Store(true)
	clock.Advance(staleGraceMultiple*testCacheTTL + time.Second)
	if enabledFor(t.Context(), p, Transcribe.name, "") {
		t.Error("the outage brought back an operational flag that was last seen off")
	}
}

func TestOperationalFlagKeepsItsValueAcrossARestart(t *testing.T) {
	db := newMemoryStore(nil)
	srv := fakePostHog(t, map[string]bool{DownloadAudio.name: true, "new-search": true})
	shutdown, err := Init(t.Context(), postHogConfig(srv.URL), slog.New(slog.DiscardHandler), WithLastKnown(db))
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if !Enabled(t.Context(), DownloadAudio) || !Enabled(t.Context(), Key{"new-search"}) {
		t.Fatal("flags that are on in PostHog evaluated to off")
	}
	shutdown()
	if enabled, ok := db.get(DownloadAudio.name); !ok || !enabled {
		t.Fatalf("stored %s = %v, %v; want true", DownloadAudio, enabled, ok)
	}
	if _, ok := db.get("new-search"); ok {
		t.Error("a rollout flag was stored")
	}

	initFlags(t, postHogConfig(unreachablePostHogURL()), WithLastKnown(db))
	if !Enabled(t.Context(), DownloadAudio) {
		t.Error("an operational flag went off after a restart while PostHog was unreachable")
	}
	if Enabled(t.Context(), Key{"new-search"}) {
		t.Error("a rollout flag evaluated to on after a restart while PostHog was unreachable")
	}
	if Enabled(t.Context(), Transcribe) {
		t.Error("an operational flag with no stored value evaluated to on")
	}
}

func TestStoredValueIsWrittenOnlyWhenItChanges(t *testing.T) {
	db := newMemoryStore(map[string]bool{AgendaChanges.name: true})
	fake := newCountingPostHog(t, map[string]bool{AgendaChanges.name: true})
	clock := newFakeClock()
	p := newCachedProvider(t, fake.srv.URL, testCacheTTL, clock)
	p.lastKnown.attach(t.Context(), db)

	for range 3 {
		enabledFor(t.Context(), p, AgendaChanges.name, "")
		clock.Advance(testCacheTTL)
	}
	if n := db.saveCount(); n != 0 {
		t.Errorf("an unchanged value was written %d times", n)
	}

	fake.set(AgendaChanges.name, false)
	for range 3 {
		enabledFor(t.Context(), p, AgendaChanges.name, "")
		clock.Advance(testCacheTTL)
	}
	if n := db.saveCount(); n != 1 {
		t.Errorf("a changed value was written %d times, want once", n)
	}
	if enabled, _ := db.get(AgendaChanges.name); enabled {
		t.Error("the stored value is still on after the flag was turned off")
	}
}

func TestFailedWriteIsRetriedOnTheNextEvaluation(t *testing.T) {
	db := newMemoryStore(nil)
	db.saveErr = errors.New("database unavailable")
	fake := newCountingPostHog(t, map[string]bool{SummarizeAgendas.name: true})
	p := newCachedProvider(t, fake.srv.URL, 0, nil)
	p.lastKnown.attach(t.Context(), db)

	enabledFor(t.Context(), p, SummarizeAgendas.name, "")
	if _, ok := db.get(SummarizeAgendas.name); ok {
		t.Fatal("a value was stored while the store failed")
	}
	db.mu.Lock()
	db.saveErr = nil
	db.mu.Unlock()
	enabledFor(t.Context(), p, SummarizeAgendas.name, "")
	if enabled, ok := db.get(SummarizeAgendas.name); !ok || !enabled {
		t.Errorf("stored value = %v, %v after the store recovered; want true", enabled, ok)
	}
}

func TestIdentityEvaluationsDoNotTouchTheLastKnownValue(t *testing.T) {
	db := newMemoryStore(nil)
	fake := newCountingPostHog(t, map[string]bool{CheckAgencies.name: true})
	clock := newFakeClock()
	p := newCachedProvider(t, fake.srv.URL, testCacheTTL, clock)
	p.lastKnown.attach(t.Context(), db)

	enabledFor(t.Context(), p, CheckAgencies.name, "user_01")
	if _, ok := db.get(CheckAgencies.name); ok {
		t.Error("an evaluation for a user identity was stored as the server value")
	}
	enabledFor(t.Context(), p, CheckAgencies.name, "")
	fake.failing.Store(true)
	clock.Advance(staleGraceMultiple*testCacheTTL + time.Second)
	if enabledFor(t.Context(), p, CheckAgencies.name, "user_01") {
		t.Error("the server's last known value was served for a user identity")
	}
}

func TestLoadFailureLeavesFlagsFailingClosed(t *testing.T) {
	db := newMemoryStore(map[string]bool{CheckAgencies.name: true})
	db.loadErr = errors.New("database unavailable")
	var logs lockedBuffer
	shutdown, err := Init(t.Context(), postHogConfig(unreachablePostHogURL()), slog.New(slog.NewTextHandler(&logs, nil)), WithLastKnown(db))
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(shutdown)

	if Enabled(t.Context(), CheckAgencies) {
		t.Error("an operational flag evaluated to on with no value loaded and PostHog unreachable")
	}
	if out := logs.String(); !strings.Contains(out, "last known values not loaded") {
		t.Errorf("expected a warning about the failed load, got:\n%s", out)
	}
}

func TestDegradedAndRecoveredAreEachLoggedOnce(t *testing.T) {
	fake := newCountingPostHog(t, map[string]bool{CheckAgencies.name: true})
	clock := newFakeClock()
	var logs lockedBuffer
	cfg := postHogConfig(fake.srv.URL)
	cfg.PostHogCacheTTL = testCacheTTL
	p, err := newPostHogProvider(cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	p.cache.clock = clock
	t.Cleanup(p.Shutdown)

	enabledFor(t.Context(), p, CheckAgencies.name, "")
	fake.failing.Store(true)
	for range 8 {
		clock.Advance(testCacheTTL)
		enabledFor(t.Context(), p, CheckAgencies.name, "")
	}
	fake.failing.Store(false)
	for range 3 {
		clock.Advance(testCacheTTL)
		enabledFor(t.Context(), p, CheckAgencies.name, "")
	}

	out := logs.String()
	if n := strings.Count(out, "feature flags degraded"); n != 1 {
		t.Errorf("degraded logged %d times, want once:\n%s", n, out)
	}
	if n := strings.Count(out, "feature flags recovered"); n != 1 {
		t.Errorf("recovered logged %d times, want once:\n%s", n, out)
	}
	if strings.Index(out, "feature flags degraded") > strings.Index(out, "feature flags recovered") {
		t.Errorf("recovered was logged before degraded:\n%s", out)
	}
	if n := strings.Count(out, "level=WARN"); n != 2 {
		t.Errorf("logged %d warnings during the outage, want 2:\n%s", n, out)
	}
}
