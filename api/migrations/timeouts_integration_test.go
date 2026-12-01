//go:build integration

package migrations

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

func TestUpFailsWhenATableLockOutlastsItsTimeouts(t *testing.T) {
	tests := map[string]struct {
		timeouts config.Migration
		code     string
	}{
		"lock timeout":      {config.Migration{LockTimeout: 200 * time.Millisecond, StatementTimeout: time.Minute}, "55P03"},
		"statement timeout": {config.Migration{LockTimeout: time.Minute, StatementTimeout: 200 * time.Millisecond}, "57014"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			_, pool, _ := isolatedProvider(t)
			logger := slog.New(slog.DiscardHandler)
			if err := Up(ctx, pool, config.Migration{LockTimeout: time.Minute, StatementTimeout: time.Minute}, logger); err != nil {
				t.Fatalf("first Up: %v", err)
			}

			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck
			if _, err := tx.Exec(ctx, `LOCK TABLE goose_db_version IN ACCESS EXCLUSIVE MODE`); err != nil {
				t.Fatal(err)
			}

			bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			err = Up(bounded, pool, tc.timeouts, logger)
			if bounded.Err() != nil {
				t.Fatalf("Up was still blocked after 30s: %v", err)
			}

			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != tc.code {
				t.Fatalf("Up = %v, want SQLSTATE %s", err, tc.code)
			}
		})
	}
}

func TestUpWaitsForTheMigrationLockBeyondTheLockTimeout(t *testing.T) {
	ctx := t.Context()
	_, pool, _ := isolatedProvider(t)

	holder, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- Up(ctx, pool, config.Migration{LockTimeout: 100 * time.Millisecond, StatementTimeout: time.Minute}, slog.New(slog.DiscardHandler))
	}()

	select {
	case err := <-done:
		t.Fatalf("Up returned %v while another runner held the migration lock", err)
	case <-time.After(500 * time.Millisecond):
	}

	if _, err := holder.Exec(ctx, `SELECT pg_advisory_unlock($1)`, lockID); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Up after the migration lock was released: %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("Up did not finish within a minute of the migration lock being released")
	}
}
