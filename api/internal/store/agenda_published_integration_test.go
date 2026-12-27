//go:build integration

package store_test

import (
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func withPublished(in store.AgendaVersionInput, at time.Time) store.AgendaVersionInput {
	in.SourcePublishedAt = at
	return in
}

func TestAddAgendaVersionKeepsTheSourcePublishedTimeOfTheLatestRead(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	meetingID := seedMeeting(t, pool, "store-test-agenda-published")
	monday := time.Date(2026, 11, 16, 8, 0, 0, 827_123_000, time.UTC)
	tuesday := monday.AddDate(0, 0, 1)

	original := agendaInput(meetingID, "agenda one")
	moved := original
	moved.SourceURL = "https://example.com/moved-published.pdf"
	reformatted := agendaInput(meetingID, "agenda  one")
	reformatted.SourceURL = moved.SourceURL
	reformatted.Equivalent = func(string) bool { return true }
	reformattedAgain := agendaInput(meetingID, "agenda   one")
	reformattedAgain.SourceURL = moved.SourceURL
	reformattedAgain.Equivalent = reformatted.Equivalent

	steps := []struct {
		name    string
		in      store.AgendaVersionInput
		at      time.Time
		version int
		created bool
	}{
		{"insert records", original, monday, 1, true},
		{"revalidate updates", original, tuesday, 1, false},
		{"revalidate with nothing new keeps", original, tuesday, 1, false},
		{"revalidate clears", original, time.Time{}, 1, false},
		{"revalidate records", original, monday, 1, false},
		{"move updates", moved, tuesday, 1, false},
		{"move clears", original, time.Time{}, 1, false},
		{"move records", moved, monday, 1, false},
		{"refresh updates", reformatted, tuesday, 1, false},
		{"refresh clears", reformattedAgain, time.Time{}, 1, false},
		{"refresh records", reformatted, monday, 1, false},
		{"insert without a time", agendaInput(meetingID, "agenda two"), time.Time{}, 2, true},
	}
	for _, step := range steps {
		got, created, err := s.AddAgendaVersion(ctx, withPublished(step.in, step.at))
		if err != nil || created != step.created || got.Version != step.version || got.SourcePublishedAt != step.at {
			t.Fatalf("%s = %+v (created %v, err %v), want version %d, created %v, published %s", step.name, got, created, err, step.version, step.created, step.at)
		}
		latest, err := s.LatestAgendaVersion(ctx, meetingID)
		if err != nil || latest.SourcePublishedAt != step.at {
			t.Fatalf("%s: latest = %+v (%v), want published %s", step.name, latest, err, step.at)
		}
	}
}

func TestRevalidatingTheSourcePublishedTimeLeavesUpdatedAtAlone(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	in := agendaInput(seedMeeting(t, pool, "store-test-agenda-published-revalidate"), "agenda one")

	first, _, err := s.AddAgendaVersion(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	same, created, err := s.AddAgendaVersion(ctx, withPublished(in, time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC)))
	if err != nil || created || same.ID != first.ID || same.SourcePublishedAt.IsZero() || !same.UpdatedAt.Equal(first.UpdatedAt) {
		t.Errorf("revalidated = %+v (created %v, err %v), want version 1 with the time and the same updated_at", same, created, err)
	}
}
