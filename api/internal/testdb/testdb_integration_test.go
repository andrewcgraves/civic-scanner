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

func TestPackageDatabaseClonesTheNamedTemplate(t *testing.T) {
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Fatal("DATABASE_URL must be set for integration tests")
	}
	admin, err := pgx.Connect(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.WithoutCancel(t.Context())) })
	source := "civic_source_" + strconv.Itoa(os.Getpid())
	createDatabases(t, admin, source)
	sourceURL, err := withDatabase(base, source)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := pgx.Connect(t.Context(), sourceURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Exec(t.Context(), `CREATE TABLE marker (note text); INSERT INTO marker VALUES ('from source')`); err != nil {
		t.Fatal(err)
	}
	if err := seed.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	url, err := createPackageDatabase(t.Context(), base, source)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = clone.Close(context.WithoutCancel(t.Context()))
		_ = dropDatabase(context.WithoutCancel(t.Context()), admin, databasePrefix+strconv.Itoa(os.Getpid()))
	})
	var note string
	if err := clone.QueryRow(t.Context(), `SELECT note FROM marker`).Scan(&note); err != nil {
		t.Fatalf("read marker from the package database: %v", err)
	}
	if note != "from source" {
		t.Errorf("marker = %q, want %q", note, "from source")
	}
}
