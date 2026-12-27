package migrations

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

func TestUpFailsWhenDatabaseUnreachable(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://127.0.0.1:1/civic?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	err = Up(t.Context(), pool, config.Migration{}, slog.New(slog.DiscardHandler))
	if err == nil || !strings.HasPrefix(err.Error(), "acquire lock connection:") {
		t.Fatalf("err = %v, want acquire lock connection error", err)
	}
}

func TestFingerprintChangesWithAnyMigration(t *testing.T) {
	base := fstest.MapFS{
		"00001_a.sql": {Data: []byte("CREATE TABLE a ();")},
		"00002_b.sql": {Data: []byte("CREATE TABLE b ();")},
		"README.md":   {Data: []byte("ignored")},
	}
	want, err := fingerprint(base)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := fingerprint(base); again != want {
		t.Fatalf("fingerprint is not stable: %s then %s", want, again)
	}

	variants := map[string]fstest.MapFS{
		"edited":  {"00001_a.sql": base["00001_a.sql"], "00002_b.sql": {Data: []byte("CREATE TABLE c ();")}},
		"renamed": {"00001_a.sql": base["00001_a.sql"], "00003_b.sql": base["00002_b.sql"]},
		"added":   {"00001_a.sql": base["00001_a.sql"], "00002_b.sql": base["00002_b.sql"], "00003_c.sql": {Data: []byte("")}},
	}
	for name, fsys := range variants {
		got, err := fingerprint(fsys)
		if err != nil {
			t.Fatal(err)
		}
		if got == want {
			t.Errorf("%s: fingerprint did not change", name)
		}
	}

	withDoc := fstest.MapFS{"00001_a.sql": base["00001_a.sql"], "00002_b.sql": base["00002_b.sql"]}
	if got, _ := fingerprint(withDoc); got != want {
		t.Errorf("a non-SQL file changed the fingerprint")
	}

	if got, err := Fingerprint(); err != nil || len(got) != 64 {
		t.Errorf("Fingerprint() = %q, %v; want a sha256 hex digest", got, err)
	}
}

func TestWaitUntilCurrentGivesUpWhenDatabaseUnreachable(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://127.0.0.1:1/civic?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	var logs strings.Builder
	err = WaitUntilCurrent(t.Context(), pool, 200*time.Millisecond, 50*time.Millisecond, slog.New(slog.NewTextHandler(&logs, nil)))
	if !errors.Is(err, ErrSchemaBehind) {
		t.Fatalf("err = %v, want ErrSchemaBehind", err)
	}
	if !strings.Contains(logs.String(), "waiting for the API service to apply database migrations") {
		t.Errorf("no waiting log, got:\n%s", logs.String())
	}
}

func TestWaitUntilCurrentStopsWhenCancelled(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://127.0.0.1:1/civic?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitUntilCurrent(ctx, pool, time.Minute, time.Second, slog.New(slog.DiscardHandler)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
