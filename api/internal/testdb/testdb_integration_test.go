//go:build integration

package testdb

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
)

func lockedAdmin(t *testing.T) (*pgx.Conn, string) {
	t.Helper()
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Fatal("DATABASE_URL must be set for integration tests")
	}
	admin, err := pgx.Connect(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.WithoutCancel(t.Context())) })
	if _, err := admin.Exec(t.Context(), `SELECT pg_advisory_lock($1)`, setupLockID); err != nil {
		t.Fatal(err)
	}
	return admin, base
}

func createDatabases(t *testing.T, admin *pgx.Conn, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := admin.Exec(t.Context(), `CREATE DATABASE `+ident(name)); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = dropDatabase(context.WithoutCancel(t.Context()), admin, name) })
	}
}

func databaseExists(t *testing.T, admin *pgx.Conn, name string) bool {
	t.Helper()
	var exists bool
	if err := admin.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func TestBuildingATemplateDropsOnlyStaleTemplates(t *testing.T) {
	admin, base := lockedAdmin(t)
	suffix := strconv.Itoa(os.Getpid())
	stale := templatePrefix + "stale_" + suffix
	fresh := templatePrefix + "fresh_" + suffix
	unrelated := "civic_templates_" + suffix
	createDatabases(t, admin, stale, unrelated)
	t.Cleanup(func() { _ = dropDatabase(context.WithoutCancel(t.Context()), admin, fresh) })

	if err := ensureTemplate(t.Context(), admin, base, fresh); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]bool{fresh: true, stale: false, unrelated: true} {
		if got := databaseExists(t, admin, name); got != want {
			t.Errorf("database %s exists = %v, want %v", name, got, want)
		}
	}
}
