package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type StaleAgency struct {
	Slug          string
	Name          string
	LastCheckedAt time.Time
}

func (s *Store) RecordAgencyCheckTx(ctx context.Context, tx pgx.Tx, agencyID uuid.UUID, checkedAt time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE agencies SET last_checked_at = $2 WHERE id = $1`, agencyID, checkedAt); err != nil {
		return fmt.Errorf("record agency check: %w", err)
	}
	return nil
}

func (s *Store) ListStaleAgencies(ctx context.Context, slugs []string, before time.Time) ([]StaleAgency, error) {
	rows, err := s.pool.Query(ctx, `
SELECT slug, name, last_checked_at
FROM agencies
WHERE status = $1 AND slug = ANY($2) AND last_checked_at < $3
ORDER BY name, slug`, AgencyStatusLive, slugs, before)
	if err != nil {
		return nil, fmt.Errorf("list stale agencies: %w", err)
	}
	agencies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StaleAgency])
	if err != nil {
		return nil, fmt.Errorf("list stale agencies: %w", err)
	}
	return agencies, nil
}
