//go:build integration

package migrations

import (
	"testing"
)

func TestMeetingBoardMembersMigration(t *testing.T) {
	ctx := t.Context()
	provider, pool, schema := isolatedProvider(t)

	if _, err := provider.UpTo(ctx, 31); err != nil {
		t.Fatalf("UpTo(31): %v", err)
	}
	var agencyID, meetingID string
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ('roster', 'R', 'live', 'https://r.example') RETURNING id`).Scan(&agencyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO meetings (agency_id, title, starts_at, status, source_url, source_id)
VALUES ($1, 'Board', now(), 'held', 'https://r.example/1', '1') RETURNING id`, agencyID).Scan(&meetingID); err != nil {
		t.Fatal(err)
	}

	for _, role := range []string{"chair", "vice_chair", "member", "alternate", "ex_officio"} {
		if _, err := pool.Exec(ctx, `INSERT INTO meeting_board_members (meeting_id, name, role, voting, source) VALUES ($1, $2, $2, true, 'agenda')`, meetingID, role); err != nil {
			t.Errorf("role %s: %v", role, err)
		}
	}
	var seat string
	var attendanceUnknown, created bool
	if err := pool.QueryRow(ctx, `SELECT seat, present IS NULL, created_at IS NOT NULL FROM meeting_board_members WHERE meeting_id = $1 AND name = 'chair'`, meetingID).
		Scan(&seat, &attendanceUnknown, &created); err != nil || seat != "" || !attendanceUnknown || !created {
		t.Errorf("defaults: seat %q, attendance unknown %v, created_at set %v, err %v", seat, attendanceUnknown, created, err)
	}

	insert := `INSERT INTO meeting_board_members (meeting_id, name, role, voting, source) VALUES ($1, $2, $3, $4, $5)`
	for name, tc := range map[string]struct {
		row              []any
		code, constraint string
	}{
		"same name twice": {[]any{meetingID, "chair", "member", true, "agenda"}, "23505", "meeting_board_members_pkey"},
		"unknown role":    {[]any{meetingID, "a", "treasurer", true, "agenda"}, "23514", "meeting_board_members_role_check"},
		"empty source":    {[]any{meetingID, "a", "member", true, ""}, "23514", "meeting_board_members_source_check"},
		"unknown meeting": {[]any{"00000000-0000-0000-0000-000000000001", "a", "member", true, "agenda"}, "23503", "meeting_board_members_meeting_id_fkey"},
		"no name":         {[]any{meetingID, nil, "member", true, "agenda"}, "23502", ""},
		"voting unknown":  {[]any{meetingID, "a", "member", nil, "agenda"}, "23502", ""},
	} {
		_, err := pool.Exec(ctx, insert, tc.row...)
		if code, constraint := pgCode(err); code != tc.code || constraint != tc.constraint {
			t.Errorf("%s: err = %v, want code %s on %q", name, err, tc.code, tc.constraint)
		}
	}

	if _, err := provider.DownTo(ctx, 30); err != nil {
		t.Fatalf("DownTo(30): %v", err)
	}
	if tableExists(t, pool, schema, "meeting_board_members") {
		t.Error("meeting_board_members still exists after migrating down")
	}
	if !tableExists(t, pool, schema, "meetings") {
		t.Error("meetings missing after rolling back only 00031")
	}
}
