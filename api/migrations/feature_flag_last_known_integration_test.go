//go:build integration

package migrations

import (
	"testing"
)

func TestFeatureFlagLastKnownMigration(t *testing.T) {
	ctx := t.Context()
	provider, pool, schema := isolatedProvider(t)

	if _, err := provider.UpTo(ctx, 28); err != nil {
		t.Fatalf("UpTo(28): %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO feature_flag_last_known (flag, enabled) VALUES ('ingest-transcribe', true)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var updated bool
	if err := pool.QueryRow(ctx, `SELECT updated_at IS NOT NULL FROM feature_flag_last_known WHERE flag = 'ingest-transcribe'`).Scan(&updated); err != nil || !updated {
		t.Errorf("updated_at default = %v, %v; want set", updated, err)
	}
	_, err := pool.Exec(ctx, `INSERT INTO feature_flag_last_known (flag, enabled) VALUES ('ingest-transcribe', false)`)
	if code, constraint := pgCode(err); code != "23505" || constraint != "feature_flag_last_known_pkey" {
		t.Errorf("duplicate flag: err = %v, want feature_flag_last_known_pkey", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO feature_flag_last_known (flag, enabled) VALUES ('', true)`)
	if _, constraint := pgCode(err); constraint != "feature_flag_last_known_flag_check" {
		t.Errorf("empty flag: err = %v, want feature_flag_last_known_flag_check", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO feature_flag_last_known (flag) VALUES ('ingest-check-agencies')`)
	if code, _ := pgCode(err); code != "23502" {
		t.Errorf("missing enabled: err = %v, want a not-null violation", err)
	}

	if _, err := provider.DownTo(ctx, 27); err != nil {
		t.Fatalf("DownTo(27): %v", err)
	}
	if tableExists(t, pool, schema, "feature_flag_last_known") {
		t.Error("feature_flag_last_known still exists after migrating down")
	}
}
