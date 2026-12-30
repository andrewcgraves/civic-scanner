//go:build integration

package migrations

import "testing"

func TestLiveAgencyMigrationsRollBackWithoutLosingMeetingsAndReapply(t *testing.T) {
	cases := []struct {
		slug, name, website, siteKey string
		previous                     int64
	}{
		{"lossan", "LOSSAN Rail Corridor Agency", "http://lossan.org", "lossan.org", 29},
		{"sandag", "San Diego Association of Governments", "https://www.sandag.org", "sandag.org", 30},
	}
	for _, c := range cases {
		t.Run(c.slug, func(t *testing.T) {
			ctx := t.Context()
			provider, pool, _ := isolatedProvider(t)

			if _, err := provider.Up(ctx); err != nil {
				t.Fatalf("Up: %v", err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO meetings (agency_id, title, starts_at, source_id)
SELECT id, 'Board', now(), 'kept' FROM agencies WHERE slug = $1`, c.slug); err != nil {
				t.Fatal(err)
			}

			assertAgency := func(step, wantStatus string) {
				t.Helper()
				var name, status, website, siteKey string
				var meetings int
				if err := pool.QueryRow(ctx, `SELECT a.name, a.status, a.website, w.site_key,
    (SELECT count(*) FROM meetings m WHERE m.agency_id = a.id AND m.source_id = 'kept')
FROM agencies a JOIN agency_websites w ON w.agency_id = a.id WHERE a.slug = $1`, c.slug).Scan(&name, &status, &website, &siteKey, &meetings); err != nil {
					t.Fatalf("%s: %v", step, err)
				}
				if name != c.name || status != wantStatus || website != c.website || siteKey != c.siteKey || meetings != 1 {
					t.Errorf("%s: agency = (%s, %s, %s, %s) with %d meetings, want (%s, %s, %s, %s) with one meeting", step, name, status, website, siteKey, meetings, c.name, wantStatus, c.website, c.siteKey)
				}
			}
			assertAgency("after Up", "live")

			if _, err := provider.DownTo(ctx, c.previous); err != nil {
				t.Fatalf("DownTo(%d): %v", c.previous, err)
			}
			assertAgency("after rolling back", "pending")

			if _, err := provider.Up(ctx); err != nil {
				t.Fatalf("Up after Down: %v", err)
			}
			assertAgency("after reapplying", "live")
		})
	}
}
