//go:build integration

package store_test

import (
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func withValidators(in store.AgendaVersionInput, etag, lastModified string) store.AgendaVersionInput {
	in.ETag, in.LastModified = etag, lastModified
	return in
}

func TestAddAgendaVersionKeepsTheValidatorsOfTheLatestFetch(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	meetingID := seedMeeting(t, pool, "store-test-agenda-validators")
	const monday, tuesday = "Mon, 16 Nov 2026 08:00:00 GMT", "Tue, 17 Nov 2026 08:00:00 GMT"

	first, created, err := s.AddAgendaVersion(ctx, withValidators(agendaInput(meetingID, "agenda one"), `"v1"`, monday))
	if err != nil || !created || first.ETag != `"v1"` || first.LastModified != monday {
		t.Fatalf("first add = %+v (created %v, err %v), want validators v1 and %s", first, created, err, monday)
	}

	same, created, err := s.AddAgendaVersion(ctx, withValidators(agendaInput(meetingID, "agenda one"), `"v2"`, tuesday))
	if err != nil || created || same.ID != first.ID || same.ETag != `"v2"` || same.LastModified != tuesday || !same.UpdatedAt.Equal(first.UpdatedAt) {
		t.Errorf("unchanged add with new validators = %+v (created %v, err %v), want version 1 revalidated with v2", same, created, err)
	}
	latest, err := s.LatestAgendaVersion(ctx, meetingID)
	if err != nil || latest.ETag != `"v2"` || latest.LastModified != tuesday {
		t.Errorf("latest = %+v (%v), want the revalidated validators", latest, err)
	}

	cleared, _, err := s.AddAgendaVersion(ctx, agendaInput(meetingID, "agenda one"))
	if err != nil || cleared.ID != first.ID || cleared.ETag != "" || cleared.LastModified != "" {
		t.Errorf("unchanged add without validators = %+v (%v), want them cleared", cleared, err)
	}

	moved := withValidators(agendaInput(meetingID, "agenda one"), `"v3"`, "")
	moved.SourceURL = "https://example.com/moved.pdf"
	got, created, err := s.AddAgendaVersion(ctx, moved)
	if err != nil || created || got.SourceURL != moved.SourceURL || got.ETag != `"v3"` || got.LastModified != "" {
		t.Errorf("moved add = %+v (created %v, err %v), want the new url with v3", got, created, err)
	}

	refresh := withValidators(agendaInput(meetingID, "agenda  one"), `"v4"`, tuesday)
	refresh.SourceURL = moved.SourceURL
	refresh.Equivalent = func(string) bool { return true }
	got, created, err = s.AddAgendaVersion(ctx, refresh)
	if err != nil || created || !got.RefreshedInPlace || got.ETag != `"v4"` || got.LastModified != tuesday {
		t.Errorf("refreshed add = %+v (created %v, err %v), want version 1 refreshed with v4", got, created, err)
	}

	second, created, err := s.AddAgendaVersion(ctx, agendaInput(meetingID, "agenda two"))
	if err != nil || !created || second.Version != 2 || second.ETag != "" || second.LastModified != "" {
		t.Errorf("new content without validators = %+v (created %v, err %v), want version 2 with none", second, created, err)
	}
}
