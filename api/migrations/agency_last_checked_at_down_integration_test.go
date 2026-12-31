//go:build integration

package migrations

import "testing"

func TestAgencyLastCheckedAtMigrationRollsBackAndReapplies(t *testing.T) {
	ctx := t.Context()
	provider, pool, schema := isolatedProvider(t)

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !columnExists(t, pool, schema, "agencies", "last_checked_at") {
		t.Fatal("last_checked_at missing after Up")
	}

	if _, err := provider.DownTo(ctx, 32); err != nil {
		t.Fatalf("DownTo(32): %v", err)
	}
	if columnExists(t, pool, schema, "agencies", "last_checked_at") {
		t.Error("last_checked_at still exists after rolling back 00033")
	}
	if !columnExists(t, pool, schema, "agenda_versions", "source_published_at") {
		t.Error("agenda_versions.source_published_at missing after rolling back only 00033")
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
	var agencies, startedNow int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE last_checked_at > now() - interval '1 hour') FROM agencies`).Scan(&agencies, &startedNow); err != nil {
		t.Fatalf("last_checked_at after reapplying: %v", err)
	}
	if agencies == 0 || startedNow != agencies {
		t.Errorf("%d of %d existing agencies start their clock at the migration, want all", startedNow, agencies)
	}
}
