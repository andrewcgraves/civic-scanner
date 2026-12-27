package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *Store) LastKnownFlags(ctx context.Context) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT flag, enabled FROM feature_flag_last_known`)
	if err != nil {
		return nil, fmt.Errorf("query last known flags: %w", err)
	}
	values := map[string]bool{}
	var flag string
	var enabled bool
	if _, err := pgx.ForEachRow(rows, []any{&flag, &enabled}, func() error {
		values[flag] = enabled
		return nil
	}); err != nil {
		return nil, fmt.Errorf("scan last known flags: %w", err)
	}
	return values, nil
}

func (s *Store) SaveLastKnownFlag(ctx context.Context, flag string, enabled bool) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO feature_flag_last_known (flag, enabled, updated_at) VALUES ($1, $2, now())
ON CONFLICT (flag) DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = EXCLUDED.updated_at`, flag, enabled)
	if err != nil {
		return fmt.Errorf("save last known flag %s: %w", flag, err)
	}
	return nil
}
