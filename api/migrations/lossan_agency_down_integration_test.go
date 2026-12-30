//go:build integration

package migrations

import "testing"

func TestLOSSANMigrationRollsBackWithoutLosingMeetingsAndReapplies(t *testing.T) {
	ctx := t.Context()
	provider, pool, _ := isolatedProvider(t)

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO meetings (agency_id, title, starts_at, source_id)
SELECT id, 'Board', now(), '1668' FROM agencies WHERE slug = 'lossan'`); err != nil {
		t.Fatal(err)
	}

	assertLOSSAN := func(step, wantStatus string) {
		t.Helper()
		var name, status, website, siteKey string
		var meetings int
		if err := pool.QueryRow(ctx, `SELECT a.name, a.status, a.website, w.site_key,
    (SELECT count(*) FROM meetings m WHERE m.agency_id = a.id AND m.source_id = '1668')
FROM agencies a JOIN agency_websites w ON w.agency_id = a.id WHERE a.slug = 'lossan'`).Scan(&name, &status, &website, &siteKey, &meetings); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if name != "LOSSAN Rail Corridor Agency" || status != wantStatus || website != "http://lossan.org" || siteKey != "lossan.org" || meetings != 1 {
			t.Errorf("%s: agency = (%s, %s, %s, %s) with %d meetings, want LOSSAN %s with its website, site key and one meeting", step, name, status, website, siteKey, meetings, wantStatus)
		}
	}
	assertLOSSAN("after Up", "live")

	if _, err := provider.DownTo(ctx, 29); err != nil {
		t.Fatalf("DownTo(29): %v", err)
	}
	assertLOSSAN("after rolling back 00030", "pending")

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
	assertLOSSAN("after reapplying", "live")
}
