//go:build integration

package jobs_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

var previousCheck = fixedNow.AddDate(0, 0, -3)

func setLastChecked(t *testing.T, pool *pgxpool.Pool, agencyID uuid.UUID, at time.Time) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE agencies SET last_checked_at = $2 WHERE id = $1`, agencyID, at); err != nil {
		t.Fatalf("set last checked: %v", err)
	}
}

func wantLastChecked(t *testing.T, pool *pgxpool.Pool, agencyID uuid.UUID, want time.Time) {
	t.Helper()
	var got time.Time
	if err := pool.QueryRow(t.Context(), `SELECT last_checked_at FROM agencies WHERE id = $1`, agencyID).Scan(&got); err != nil {
		t.Fatalf("read last checked: %v", err)
	}
	if !got.Equal(want) {
		t.Errorf("last_checked_at = %s, want %s", got.UTC(), want)
	}
}

func TestCheckOutcomesInLastCheckedAtAndTheCancelledLog(t *testing.T) {
	const cancelled, completed, retried = "cancelled", "completed", ""
	valid := boardMeeting("ok", fixedNow, sources.StatusScheduled)
	cases := map[string]struct {
		agency  string
		adapter sources.Adapter
		outcome string
		want    time.Time
		cause   string
	}{
		"meetings":        {agency: "live", adapter: sourcestest.Returning(valid), outcome: completed, want: fixedNow},
		"no meetings":     {agency: "live", adapter: sourcestest.Returning(), outcome: completed, want: fixedNow},
		"adapter error":   {agency: "live", adapter: sourcestest.Failing(&fetch.Error{StatusCode: 404, Err: errors.New("calendar moved")}), outcome: cancelled, want: previousCheck, cause: "calendar moved"},
		"invalid meeting": {agency: "live", adapter: sourcestest.Returning(valid, boardMeeting("", fixedNow, sources.StatusScheduled)), outcome: cancelled, want: previousCheck, cause: sources.ErrInvalidMeeting.Error()},
		"retryable error": {agency: "live", adapter: sourcestest.Failing(&fetch.Error{StatusCode: 503, Retryable: true, Err: errors.New("unavailable")}), outcome: retried, want: previousCheck},
		"not live":        {agency: "pending", adapter: sourcestest.Returning(valid), outcome: completed, want: previousCheck},
		"no adapter":      {agency: "live", outcome: completed, want: previousCheck},
	}
	pool := testdb.Pool(t)
	suffix := randomSuffix(t)
	slugOf := func(name string) string {
		return "jobs-test-outcome-" + strings.ReplaceAll(name, " ", "-") + "-" + suffix
	}
	agencies := map[string]uuid.UUID{}
	adapters := map[string]sources.Adapter{}
	for name, tc := range cases {
		agencies[name] = seedAgency(t, pool, slugOf(name), tc.agency)
		setLastChecked(t, pool, agencies[name], previousCheck)
		if tc.adapter != nil {
			adapters[slugOf(name)] = tc.adapter
		}
	}
	logs := &syncBuffer{}
	h := startLogged(t, pool, jobs.Config{Registry: registry(adapters)}, slog.New(slog.NewJSONHandler(logs, nil)))

	jobIDs := map[string]int64{}
	for name := range cases {
		jobIDs[name] = h.check(slugOf(name), day(0))
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			id := jobIDs[name]
			if tc.outcome == retried {
				h.waitForError(id)
			} else {
				testdb.WaitForJobState(t, pool, id, tc.outcome)
			}
			wantLastChecked(t, pool, agencies[name], tc.want)

			var lines []map[string]any
			for _, r := range logs.records("agency check cancelled") {
				if r["agency_slug"] == slugOf(name) {
					lines = append(lines, r)
				}
			}
			if tc.outcome != cancelled {
				if len(lines) != 0 {
					t.Errorf("logged as cancelled: %v", lines)
				}
				return
			}
			if len(lines) != 1 {
				t.Fatalf("cancelled lines = %v, want one", lines)
			}
			line := lines[0]
			if line["level"] != "ERROR" || line["job_id"] != float64(id) || line["trigger"] != "scheduled" {
				t.Errorf("cancelled line = %v, want ERROR with job_id %d and trigger scheduled", line, id)
			}
			if cause, _ := line["error"].(string); !strings.Contains(cause, tc.cause) {
				t.Errorf("error = %q, want it to contain %q", cause, tc.cause)
			}
		})
	}
}
