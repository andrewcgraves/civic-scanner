//go:build integration

package escribe_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/escribe"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func TestCheckAgencyStoresSANDAGBoardMeetingsFromTheRecordedCalendar(t *testing.T) {
	ctx := context.WithoutCancel(t.Context())
	pool := testdb.Pool(t)
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	slug := "escribe-test-" + hex.EncodeToString(suffix)
	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO agencies (slug, name, status, website) VALUES ($1, $1, 'live', 'https://example.org') RETURNING id`,
		slug).Scan(&agencyID); err != nil {
		t.Fatalf("insert agency: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM meetings WHERE agency_id = $1`, agencyID)
		_, _ = pool.Exec(ctx, `DELETE FROM agencies WHERE id = $1`, agencyID)
	})

	clock := sourcestest.NewClock(recordedAt)
	queue := "escribe_test_" + hex.EncodeToString(suffix)
	client, err := jobs.NewClient(pool, slog.New(slog.DiscardHandler), jobs.Config{
		Registry: sources.NewRegistry(
			sources.Deps{Fetcher: fetchtest.Returning(fixture(t, "sandag_calendar.json")), Clock: clock},
			map[string]sources.Constructor{slug: escribe.Constructor(escribe.SANDAG)}),
		Clock:          clock,
		Enabled:        func(context.Context, featureflags.Key) bool { return true },
		Queue:          queue,
		NoPeriodicJobs: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Stop(ctx) })
	inserted, err := client.Insert(ctx, jobs.CheckAgencyArgs{AgencySlug: slug}, &river.InsertOpts{Queue: queue})
	if err != nil {
		t.Fatalf("insert check job: %v", err)
	}
	testdb.WaitForJobState(t, pool, inserted.Job.ID, "completed")

	page, err := store.New(pool).ListMeetings(ctx, agencyID, store.ListMeetingsParams{Limit: store.MaxMeetingsLimit})
	if err != nil {
		t.Fatalf("list meetings: %v", err)
	}
	type row struct {
		startsAt time.Time
		status   store.MeetingStatus
		page     string
	}
	want := map[string]row{
		"8decf190-3e21-42d9-a7a9-bd932ff29547": {time.Date(2026, 12, 11, 17, 0, 0, 0, time.UTC), "held", meetingPage("8decf190-3e21-42d9-a7a9-bd932ff29547")},
		"ce017920-f54e-4c0c-8aea-6843d555f3ca": {time.Date(2027, 2, 12, 17, 0, 0, 0, time.UTC), "scheduled", portalURL},
		"1017b936-baf2-4f85-9538-78c7658fd7c0": {time.Date(2027, 3, 12, 17, 0, 0, 0, time.UTC), "scheduled", portalURL},
		"b7ad1806-3cfc-4746-8dcb-c2b59fde3348": {time.Date(2027, 3, 26, 16, 0, 0, 0, time.UTC), "scheduled", portalURL},
	}
	if len(page.Meetings) != len(want) {
		t.Fatalf("stored %d meetings, want %d: %+v", len(page.Meetings), len(want), page.Meetings)
	}
	for _, m := range page.Meetings {
		if got := (row{m.StartsAt.UTC(), m.Status, m.SourceURL}); got != want[m.SourceID] || m.Title != "Board of Directors" {
			t.Errorf("meeting %s (%s) = %+v, want %+v", m.SourceID, m.Title, got, want[m.SourceID])
		}
	}
}
