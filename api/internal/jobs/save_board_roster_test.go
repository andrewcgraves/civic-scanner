package jobs

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

func rosterRegistry(a sources.Adapter) *sources.Registry {
	return sources.NewRegistry(sources.Deps{}, map[string]sources.Constructor{"la-metro": sourcestest.Constructor(a)})
}

func rosterJob() *river.Job[SaveBoardRosterArgs] {
	return &river.Job[SaveBoardRosterArgs]{
		JobRow: &rivertype.JobRow{ID: 4},
		Args:   SaveBoardRosterArgs{MeetingID: uuid.New(), AgencySlug: "la-metro"},
	}
}

func TestSaveBoardRosterArgsAndTimeout(t *testing.T) {
	if kind := (SaveBoardRosterArgs{}).Kind(); kind != "save_board_roster" {
		t.Errorf("Kind() = %q, want save_board_roster", kind)
	}
	if got := (&SaveBoardRosterWorker{}).Timeout(rosterJob()); got != 5*time.Minute {
		t.Errorf("Timeout = %v, want 5m", got)
	}
}

func TestSaveBoardRosterWithFlagOffNeverReadsTheRoster(t *testing.T) {
	fake := sourcestest.WithRoster(sourcestest.Returning(), sources.Roster{})
	w := &SaveBoardRosterWorker{logger: discard, enabled: flag(false), registry: rosterRegistry(fake)}
	if err := w.Work(t.Context(), rosterJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if reads := fake.RosterReads(); len(reads) != 0 {
		t.Errorf("roster read %d times with the flag off", len(reads))
	}
}

func TestSaveBoardRosterWithoutAReaderCompletes(t *testing.T) {
	w := &SaveBoardRosterWorker{logger: discard, enabled: flag(true), registry: rosterRegistry(sourcestest.Returning())}
	if err := w.Work(t.Context(), rosterJob()); err != nil {
		t.Fatalf("Work: %v", err)
	}
}

func TestEnqueueSaveBoardRosterOnlyForStartedMeetingsWithAReader(t *testing.T) {
	now := time.Date(2026, 10, 22, 17, 0, 0, 0, time.UTC)
	reads := rosterRegistry(sourcestest.WithRoster(sourcestest.Returning(), sources.Roster{}))
	cases := map[string]struct {
		registry *sources.Registry
		startsAt time.Time
		status   store.MeetingStatus
		enqueues bool
	}{
		"starting now":              {reads, now, store.MeetingScheduled, true},
		"held yesterday":            {reads, now.AddDate(0, 0, -1), store.MeetingHeld, true},
		"starting in a moment":      {reads, now.Add(time.Second), store.MeetingScheduled, false},
		"cancelled":                 {reads, now.AddDate(0, 0, -1), store.MeetingCancelled, false},
		"adapter without a roster":  {rosterRegistry(sourcestest.Returning()), now, store.MeetingHeld, false},
		"no adapter for the agency": {sources.NewRegistry(sources.Deps{}, nil), now, store.MeetingHeld, false},
		"no registry":               {nil, now, store.MeetingHeld, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := EnqueueSaveBoardRoster{Registry: tc.registry, Clock: sourcestest.NewClock(now)}
			err := e.MeetingUpserted(t.Context(), nil, UpsertedMeeting{
				Meeting:    store.Meeting{ID: uuid.New(), StartsAt: tc.startsAt, Status: tc.status},
				AgencySlug: "la-metro",
			})
			if reachedRiver := err != nil; reachedRiver != tc.enqueues {
				t.Errorf("MeetingUpserted outside a River job = %v; want an insert attempt: %v", err, tc.enqueues)
			}
		})
	}
}

func TestEverySourceBoardRoleIsAStoreRole(t *testing.T) {
	want := map[sources.BoardRole]store.BoardRole{
		sources.RoleChair:     store.BoardRoleChair,
		sources.RoleViceChair: store.BoardRoleViceChair,
		sources.RoleMember:    store.BoardRoleMember,
		sources.RoleAlternate: store.BoardRoleAlternate,
		sources.RoleExOfficio: store.BoardRoleExOfficio,
	}
	for from, to := range want {
		got := storedMembers(sources.Roster{Members: []sources.BoardMember{{Name: "Ada", Role: from}}})
		if got[0].Role != to {
			t.Errorf("source role %q is stored as %q, want %q", from, got[0].Role, to)
		}
	}
}
