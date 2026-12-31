//go:build integration

package legistar_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/legistar"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func checkAgencyWith(t *testing.T, cfg legistar.Config, fake *fetchtest.Fake, now time.Time) map[string]store.Meeting {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	pool := testdb.Pool(t)
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	slug := "legistar-test-" + hex.EncodeToString(suffix)

	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO agencies (slug, name, status, website) VALUES ($1, $1, 'live', 'https://example.org') RETURNING id`,
		slug).Scan(&agencyID); err != nil {
		t.Fatalf("insert agency: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM meeting_board_members WHERE meeting_id IN (SELECT id FROM meetings WHERE agency_id = $1)`, agencyID)
		_, _ = pool.Exec(ctx, `DELETE FROM meetings WHERE agency_id = $1`, agencyID)
		_, _ = pool.Exec(ctx, `DELETE FROM agencies WHERE id = $1`, agencyID)
	})

	clock := sourcestest.NewClock(now)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: clock},
		map[string]sources.Constructor{slug: legistar.Constructor(cfg)})
	queue := "legistar_test_" + hex.EncodeToString(suffix)
	client, err := jobs.NewClient(pool, slog.New(slog.DiscardHandler), jobs.Config{
		Registry:       registry,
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
	stored := map[string]store.Meeting{}
	for _, m := range page.Meetings {
		stored[m.SourceID] = m
	}
	return stored
}

func TestCheckAgencyStoresLAMetroBoardMeetingsFromRecordedResponse(t *testing.T) {
	fake := serving(fixture(t, "metro_board_events.json"))
	stored := checkAgencyWith(t, legistar.LAMetro, fake, recordedAt)
	if len(stored) != 6 {
		t.Fatalf("stored %d meetings, want 6: %v", len(stored), stored)
	}
	want := map[string]struct {
		startsAt time.Time
		status   store.MeetingStatus
	}{
		"3549": {time.Date(2026, 10, 22, 17, 0, 0, 0, time.UTC), "held"},
		"3666": {time.Date(2027, 1, 20, 17, 0, 0, 0, time.UTC), "cancelled"},
		"3354": {time.Date(2026, 1, 22, 18, 0, 0, 0, time.UTC), "held"},
	}
	for id, w := range want {
		m := stored[id]
		if !m.StartsAt.Equal(w.startsAt) || m.Status != w.status || m.SourceURL != metroPage(id) || m.Title == "" {
			t.Errorf("meeting %s = %+v, want start %s, status %s, page %s", id, m, w.startsAt, w.status, metroPage(id))
		}
	}
	events := 0
	for _, call := range fake.Calls() {
		if strings.Contains(call.URL, "/v1/metro/events?") {
			events++
		}
	}
	if events != 1 {
		t.Errorf("event requests = %d, want 1", events)
	}
}

func TestCheckAgencySavesTheRecordedRosters(t *testing.T) {
	tests := []struct {
		name          string
		cfg           legistar.Config
		events        string
		rosterRequest string
		roster        string
		now           time.Time
		sourceID      string
		source        string
		want          []sources.BoardMember
	}{
		{
			"la metro", legistar.LAMetro, "metro_board_events.json", "/v1/metro/officerecords?", "metro_office_records_2026-10-22.xml",
			recordedAt, "3549", "legistar_officerecords", laMetroOctober,
		},
		{
			"octa", legistar.OCTA, "octa_board_events.json", "/v1/octa/events/2906/eventitems?", "octa_agenda_items_2905.xml",
			time.Date(2026, 11, 10, 13, 0, 0, 0, time.UTC), "2906", "agenda", octaNovember,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			events, roster := fixture(t, tc.events), fixture(t, tc.roster)
			fake := &fetchtest.Fake{Respond: func(req fetch.Request) (fetch.Response, error) {
				switch {
				case strings.Contains(req.URL, tc.rosterRequest):
					return jsonResponse(req, roster), nil
				case strings.Contains(req.URL, "/events?"):
					return jsonResponse(req, events), nil
				}
				return fetch.Response{}, &fetch.Error{StatusCode: 404, Err: errors.New("not recorded")}
			}}
			meeting := checkAgencyWith(t, tc.cfg, fake, tc.now)[tc.sourceID]

			st := store.New(testdb.Pool(t))
			var saved []store.BoardMember
			for deadline := time.Now().Add(15 * time.Second); len(saved) == 0 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				var err error
				if saved, err = st.BoardMembers(t.Context(), meeting.ID); err != nil {
					t.Fatal(err)
				}
			}
			got := make([]sources.BoardMember, len(saved))
			for i, m := range saved {
				got[i] = sources.BoardMember{Name: m.Name, Seat: m.Seat, Role: sources.BoardRole(m.Role), Voting: m.Voting}
				if m.Source != tc.source {
					t.Errorf("%s has source %q, want %q", m.Name, m.Source, tc.source)
				}
			}
			assertMembers(t, got, tc.want)
		})
	}
}

func TestCheckAgencyStoresOCTABoardMeetingsFromRecordedResponse(t *testing.T) {
	fake := serving(fixture(t, "octa_board_events.json"))
	stored := checkAgencyWith(t, legistar.OCTA, fake, time.Date(2026, 8, 20, 13, 0, 0, 0, time.UTC))
	if len(stored) != 7 {
		t.Fatalf("stored %d meetings, want 7: %v", len(stored), stored)
	}
	want := map[int]struct {
		startsAt time.Time
		status   store.MeetingStatus
	}{
		2900: {time.Date(2026, 8, 10, 16, 30, 0, 0, time.UTC), "cancelled"},
		2901: {time.Date(2026, 8, 24, 16, 30, 0, 0, time.UTC), "scheduled"},
		2906: {time.Date(2026, 11, 9, 17, 30, 0, 0, time.UTC), "scheduled"},
	}
	for id, w := range want {
		m := stored[strconv.Itoa(id)]
		if !m.StartsAt.Equal(w.startsAt) || m.Status != w.status || m.SourceURL != octaPage(id) || m.Title != "Board" {
			t.Errorf("meeting %d = %+v, want start %s, status %s, page %s", id, m, w.startsAt, w.status, octaPage(id))
		}
	}
}

func TestCheckAgencyStoresLOSSANBoardMeetingsFromRecordedResponse(t *testing.T) {
	fake := serving(fixture(t, "lossan_board_events.xml"))
	stored := checkAgencyWith(t, legistar.LOSSAN, fake, time.Date(2026, 11, 1, 13, 0, 0, 0, time.UTC))
	if len(stored) != 2 {
		t.Fatalf("stored %d meetings, want 2: %v", len(stored), stored)
	}
	want := map[int]struct {
		startsAt time.Time
		status   store.MeetingStatus
	}{
		1668: {time.Date(2026, 10, 19, 19, 30, 0, 0, time.UTC), "held"},
		1669: {time.Date(2026, 11, 16, 19, 0, 0, 0, time.UTC), "scheduled"},
	}
	for id, w := range want {
		m := stored[strconv.Itoa(id)]
		if !m.StartsAt.Equal(w.startsAt) || m.Status != w.status || m.SourceURL != lossanPage(id) || m.Title != "Board" {
			t.Errorf("meeting %d = %+v, want start %s, status %s, page %s", id, m, w.startsAt, w.status, lossanPage(id))
		}
	}
}
