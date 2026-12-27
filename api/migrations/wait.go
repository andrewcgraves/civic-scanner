package migrations

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

var ErrSchemaBehind = errors.New("database schema is older than this build needs")

type schemaVersions struct {
	goose, gooseWant int64
	river, riverWant int
}

func (v schemaVersions) current() bool {
	return v.goose >= v.gooseWant && v.river >= v.riverWant
}

func WaitUntilCurrent(ctx context.Context, pool *pgxpool.Pool, timeout, interval time.Duration, logger *slog.Logger) error {
	return waitUntilCurrent(ctx, pool, files, timeout, interval, logger)
}

func waitUntilCurrent(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, timeout, interval time.Duration, logger *slog.Logger) error {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close() //nolint:errcheck

	gooseProvider, err := goose.NewProvider(goose.DialectPostgres, db, fsys)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	riverMigrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Logger: logger})
	if err != nil {
		return fmt.Errorf("river migrator: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	waited := false
	for {
		versions, err := readVersions(waitCtx, gooseProvider, riverMigrator)
		if err == nil && versions.current() {
			if waited {
				logger.InfoContext(ctx, "database schema is current", "goose_version", versions.goose, "river_version", versions.river)
			}
			return nil
		}
		waited = true
		logger.InfoContext(ctx, "waiting for the API service to apply database migrations",
			"goose_version", versions.goose, "goose_want", versions.gooseWant, "river_version", versions.river, "river_want", versions.riverWant,
			"error", err, "timeout", timeout.String())
		select {
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w: goose version %d of %d, river version %d of %d after %s",
				ErrSchemaBehind, versions.goose, versions.gooseWant, versions.river, versions.riverWant, timeout)
		case <-time.After(interval):
		}
	}
}

func readVersions(ctx context.Context, gooseProvider *goose.Provider, riverMigrator *rivermigrate.Migrator[pgx.Tx]) (schemaVersions, error) {
	var v schemaVersions
	if all := riverMigrator.AllVersions(); len(all) > 0 {
		v.riverWant = all[len(all)-1].Version
	}
	sources := gooseProvider.ListSources()
	if len(sources) > 0 {
		v.gooseWant = sources[len(sources)-1].Version
	}
	current, _, err := gooseProvider.GetVersions(ctx)
	if err != nil {
		return v, fmt.Errorf("read goose version: %w", err)
	}
	v.goose = current
	applied, err := riverMigrator.ExistingVersions(ctx)
	if err != nil {
		return v, fmt.Errorf("read river version: %w", err)
	}
	for _, m := range applied {
		v.river = max(v.river, m.Version)
	}
	return v, nil
}
