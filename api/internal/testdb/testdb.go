package testdb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/migrations"
)

const (
	TemplateEnv    = "TESTDB_TEMPLATE"
	databasePrefix = "civic_test_"
	templatePrefix = "civic_template_"
	setupLockID    = 7_241_905_317
)

var (
	setupOnce    sync.Once
	packageURL   string
	errPackageDB error
)

func URL(t testing.TB) string {
	t.Helper()
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Fatal("DATABASE_URL must be set for integration tests")
	}
	setupOnce.Do(func() {
		packageURL, errPackageDB = createPackageDatabase(context.Background(), base, os.Getenv(TemplateEnv))
	})
	if errPackageDB != nil {
		t.Fatalf("test database: %v", errPackageDB)
	}
	return packageURL
}

func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	pool, err := store.Open(ctx, URL(t), config.WorkerDatabaseMaxConns)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrations.Up(ctx, pool, config.Migration{}, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

func createPackageDatabase(ctx context.Context, base, template string) (string, error) {
	name := databasePrefix + strconv.Itoa(os.Getpid())

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = admin.Close(ctx) }()
	if _, err := admin.Exec(ctx, `SELECT pg_advisory_lock($1)`, setupLockID); err != nil {
		return "", fmt.Errorf("lock: %w", err)
	}

	if template == "" {
		fingerprint, err := migrations.Fingerprint()
		if err != nil {
			return "", err
		}
		template = templatePrefix + fingerprint[:16]
		if err := ensureTemplate(ctx, admin, base, template); err != nil {
			return "", err
		}
	}
	if err := dropAbandoned(ctx, admin); err != nil {
		return "", err
	}
	if err := dropDatabase(ctx, admin, name); err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+ident(name)+` TEMPLATE `+ident(template)); err != nil {
		return "", fmt.Errorf("create %s: %w", name, err)
	}
	return withDatabase(base, name)
}

func ensureTemplate(ctx context.Context, admin *pgx.Conn, base, template string) error {
	templates, err := databases(ctx, admin, templatePrefix)
	if err != nil {
		return err
	}
	if !slices.Contains(templates, template) {
		for _, stale := range templates {
			if err := dropDatabase(ctx, admin, stale); err != nil {
				return err
			}
		}
		if _, err := admin.Exec(ctx, `CREATE DATABASE `+ident(template)); err != nil {
			return fmt.Errorf("create template: %w", err)
		}
	}
	templateURL, err := withDatabase(base, template)
	if err != nil {
		return err
	}
	pool, err := store.Open(ctx, templateURL, 2)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	defer pool.Close()
	if err := migrations.Up(ctx, pool, config.Migration{}, slog.New(slog.DiscardHandler)); err != nil {
		return fmt.Errorf("migrate template: %w", err)
	}
	return nil
}

func dropAbandoned(ctx context.Context, admin *pgx.Conn) error {
	names, err := databases(ctx, admin, databasePrefix)
	if err != nil {
		return err
	}
	for _, name := range names {
		pid, err := strconv.Atoi(strings.TrimPrefix(name, databasePrefix))
		if err != nil || running(pid) {
			continue
		}
		if err := dropDatabase(ctx, admin, name); err != nil {
			return err
		}
	}
	return nil
}

func databases(ctx context.Context, admin *pgx.Conn, prefix string) ([]string, error) {
	rows, err := admin.Query(ctx, `SELECT datname FROM pg_database WHERE starts_with(datname, $1)`, prefix)
	if err != nil {
		return nil, fmt.Errorf("list %s databases: %w", prefix, err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list %s databases: %w", prefix, err)
	}
	return names, nil
}

func dropDatabase(ctx context.Context, admin *pgx.Conn, name string) error {
	if _, err := admin.Exec(ctx, `DROP DATABASE IF EXISTS `+ident(name)+` WITH (FORCE)`); err != nil {
		return fmt.Errorf("drop %s: %w", name, err)
	}
	return nil
}

func running(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func withDatabase(base, name string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	u.Path = "/" + name
	return u.String(), nil
}

func ident(name string) string {
	return pgx.Identifier{name}.Sanitize()
}

func WaitForJobState(t testing.TB, pool *pgxpool.Pool, jobID int64, want string) {
	t.Helper()
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	for {
		var state string
		if err := pool.QueryRow(t.Context(), `SELECT state FROM river_job WHERE id = $1`, jobID).Scan(&state); err != nil {
			t.Fatalf("query job %d: %v", jobID, err)
		}
		if state == want {
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("job %d state = %q after 15s, want %q", jobID, state, want)
		case <-time.After(50 * time.Millisecond):
		}
	}
}
