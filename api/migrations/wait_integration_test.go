//go:build integration

package migrations

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

var concurrentIndexMigrations = fstest.MapFS{
	"00001_create_items.sql": {Data: []byte(`-- +goose Up
CREATE TABLE IF NOT EXISTS items (id bigint PRIMARY KEY, name text NOT NULL);

-- +goose Down
DROP TABLE IF EXISTS items;
`)},
	"00002_index_items_name.sql": {Data: []byte(`-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY IF NOT EXISTS items_name_idx ON items (name);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS items_name_idx;
`)},
}

var firstMigrationOnly = fstest.MapFS{"00001_create_items.sql": concurrentIndexMigrations["00001_create_items.sql"]}

func isolatedDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Fatal("DATABASE_URL must be set for integration tests")
	}
	name := "migrations_wait_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.WithoutCancel(ctx)) })
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.WithoutCancel(ctx), `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func indexIsValid(t *testing.T, pool *pgxpool.Pool) bool {
	t.Helper()
	var valid bool
	err := pool.QueryRow(t.Context(), `SELECT indisvalid FROM pg_index WHERE indexrelid = to_regclass('items_name_idx')`).Scan(&valid)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return valid
}

func TestWorkerWaitDoesNotBlockAConcurrentIndexBuild(t *testing.T) {
	pool := isolatedDatabase(t)
	logger := slog.New(slog.DiscardHandler)

	waited := make(chan error, 1)
	go func() {
		waited <- waitUntilCurrent(t.Context(), pool, concurrentIndexMigrations, 30*time.Second, 20*time.Millisecond, logger)
	}()
	select {
	case err := <-waited:
		t.Fatalf("the wait returned %v before any migration ran", err)
	case <-time.After(200 * time.Millisecond):
	}

	timeouts := config.Migration{LockTimeout: 5 * time.Second, StatementTimeout: 10 * time.Second}
	if err := up(t.Context(), pool, concurrentIndexMigrations, timeouts, logger); err != nil {
		t.Fatalf("up with a waiting worker: %v", err)
	}
	if !indexIsValid(t, pool) {
		t.Error("the concurrent index was not built")
	}
	select {
	case err := <-waited:
		if err != nil {
			t.Errorf("wait after the migrations ran: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the wait did not return after the migrations ran")
	}
}

func TestASecondMigrationRunnerBlocksAConcurrentIndexBuild(t *testing.T) {
	ctx := t.Context()
	pool := isolatedDatabase(t)
	if err := up(ctx, pool, firstMigrationOnly, config.Migration{}, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}

	firstRunner, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer firstRunner.Release()
	if _, err := firstRunner.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		t.Fatal(err)
	}
	secondRunner, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	secondDone := make(chan error, 1)
	go func() {
		defer secondRunner.Release()
		_, err := secondRunner.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_lock($1)`, lockID)
		if err == nil {
			_, err = secondRunner.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, lockID)
		}
		secondDone <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second runner never waited for the migration lock")
		}
		time.Sleep(20 * time.Millisecond)
	}

	build, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer build.Release()
	if _, err := build.Exec(ctx, `SET statement_timeout = '1s'`); err != nil {
		t.Fatal(err)
	}
	_, buildErr := build.Exec(ctx, `CREATE INDEX CONCURRENTLY items_name_idx ON items (name)`)

	if _, err := firstRunner.Exec(ctx, `SELECT pg_advisory_unlock($1)`, lockID); err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
	if buildErr == nil || !strings.Contains(buildErr.Error(), "statement timeout") {
		t.Errorf("concurrent index build beside a waiting runner = %v, want a statement timeout", buildErr)
	}
}

func TestWaitAcceptsASchemaNewerThanTheBuild(t *testing.T) {
	pool := isolatedDatabase(t)
	logger := slog.New(slog.DiscardHandler)
	if err := up(t.Context(), pool, concurrentIndexMigrations, config.Migration{}, logger); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	if err := waitUntilCurrent(t.Context(), pool, firstMigrationOnly, 5*time.Second, time.Second, logger); err != nil {
		t.Fatalf("wait against a newer schema: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("wait took %v against a newer schema, want an immediate return", elapsed)
	}
}

func TestWaitGivesUpWhenTheSchemaStaysBehind(t *testing.T) {
	pool := isolatedDatabase(t)
	logger := slog.New(slog.DiscardHandler)
	if err := up(t.Context(), pool, firstMigrationOnly, config.Migration{}, logger); err != nil {
		t.Fatal(err)
	}

	err := waitUntilCurrent(t.Context(), pool, concurrentIndexMigrations, 300*time.Millisecond, 50*time.Millisecond, logger)
	if !errors.Is(err, ErrSchemaBehind) {
		t.Fatalf("wait = %v, want ErrSchemaBehind", err)
	}
	if !strings.Contains(err.Error(), "goose version 1 of 2") {
		t.Errorf("error %q does not name the versions", err)
	}
}

func TestWaitAcceptsTheEmbeddedMigrations(t *testing.T) {
	pool := isolatedDatabase(t)
	logger := slog.New(slog.DiscardHandler)
	if err := Up(t.Context(), pool, config.Migration{}, logger); err != nil {
		t.Fatal(err)
	}
	if err := WaitUntilCurrent(t.Context(), pool, 5*time.Second, time.Second, logger); err != nil {
		t.Fatalf("WaitUntilCurrent after Up: %v", err)
	}
}
