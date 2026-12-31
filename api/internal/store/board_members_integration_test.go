//go:build integration

package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func seedRosterMeeting(t *testing.T, pool *pgxpool.Pool, s *store.Store, agencyID uuid.UUID, sourceID string) uuid.UUID {
	t.Helper()
	m, _, err := s.UpsertMeeting(t.Context(), meetingInput(agencyID, sourceID, time.Date(2026, 10, 22, 17, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(t.Context()), `DELETE FROM meeting_board_members WHERE meeting_id = $1`, m.ID)
	})
	return m.ID
}

func assertBoard(t *testing.T, s *store.Store, meetingID uuid.UUID, want ...store.BoardMember) {
	t.Helper()
	got, err := s.BoardMembers(t.Context(), meetingID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("board members:\n got %+v\nwant %+v", got, want)
	}
}

func TestReplaceBoardMembersKeepsOnlyTheLastRosterOfThatMeeting(t *testing.T) {
	pool := testdb.Pool(t)
	s := store.New(pool)
	agencyID := seedAgency(t, pool, "store-test-roster")
	meetingID := seedRosterMeeting(t, pool, s, agencyID, "m-1")
	otherID := seedRosterMeeting(t, pool, s, agencyID, "m-2")
	assertBoard(t, s, meetingID)

	bass := store.BoardMember{Name: "Karen Bass", Seat: "Chair", Role: store.BoardRoleChair, Voting: true, Source: "legistar_officerecords"}
	roberts := store.BoardMember{Name: "Gloria Roberts", Seat: "non-voting member", Role: store.BoardRoleMember, Source: "legistar_officerecords"}
	raman := store.BoardMember{Name: "Nithya Raman", Role: store.BoardRoleMember, Voting: true, Source: "agenda"}

	for range 2 {
		if err := s.ReplaceBoardMembers(t.Context(), meetingID, []store.BoardMember{bass, roberts}); err != nil {
			t.Fatal(err)
		}
		assertBoard(t, s, meetingID, roberts, bass)
	}
	if err := s.ReplaceBoardMembers(t.Context(), otherID, []store.BoardMember{bass}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceBoardMembers(t.Context(), meetingID, []store.BoardMember{raman, roberts}); err != nil {
		t.Fatal(err)
	}
	assertBoard(t, s, meetingID, roberts, raman)
	assertBoard(t, s, otherID, bass)
}

func TestARefusedRosterLeavesTheSavedOne(t *testing.T) {
	pool := testdb.Pool(t)
	s := store.New(pool)
	meetingID := seedRosterMeeting(t, pool, s, seedAgency(t, pool, "store-test-roster-refused"), "m-1")
	saved := store.BoardMember{Name: "Karen Bass", Role: store.BoardRoleChair, Voting: true, Source: "agenda"}
	if err := s.ReplaceBoardMembers(t.Context(), meetingID, []store.BoardMember{saved}); err != nil {
		t.Fatal(err)
	}

	twice := store.BoardMember{Name: "Janice Hahn", Role: store.BoardRoleMember, Voting: true, Source: "agenda"}
	if err := s.ReplaceBoardMembers(t.Context(), meetingID, []store.BoardMember{twice, twice}); err == nil {
		t.Error("a roster with the same name twice was accepted")
	}
	assertBoard(t, s, meetingID, saved)
}

func TestReplaceBoardMembersOfAnUnknownMeeting(t *testing.T) {
	s := store.New(testdb.Pool(t))
	err := s.ReplaceBoardMembers(t.Context(), uuid.New(), []store.BoardMember{{Name: "A", Role: store.BoardRoleMember, Source: "agenda"}})
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
