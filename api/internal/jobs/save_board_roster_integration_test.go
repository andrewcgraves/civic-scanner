//go:build integration

package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

var (
	chair    = sources.BoardMember{Name: "Ada Lovelace", Seat: "Chair", Role: sources.RoleChair, Voting: true}
	observer = sources.BoardMember{Name: "Grace Hopper", Seat: "Ex-Officio", Role: sources.RoleExOfficio}
	newcomer = sources.BoardMember{Name: "Katherine Johnson", Role: sources.RoleMember, Voting: true}

	storedChair    = store.BoardMember{Name: "Ada Lovelace", Seat: "Chair", Role: store.BoardRoleChair, Voting: true, Source: "agenda"}
	storedObserver = store.BoardMember{Name: "Grace Hopper", Seat: "Ex-Officio", Role: store.BoardRoleExOfficio, Source: "agenda"}
	storedNewcomer = store.BoardMember{Name: "Katherine Johnson", Role: store.BoardRoleMember, Voting: true, Source: "agenda"}
)

func roster(members ...sources.BoardMember) sources.Roster {
	return sources.Roster{Source: sources.RosterFromAgenda, Members: members}
}

type rosterRun struct {
	*harness
	slug   string
	agency uuid.UUID
	fake   *sourcestest.RosterAdapter
	logs   *syncBuffer
}

func newRosterRun(t *testing.T, r sources.Roster, meetings ...sources.Meeting) *rosterRun {
	t.Helper()
	pool := testdb.Pool(t)
	slug := "jobs-test-roster-" + randomSuffix(t)
	run := &rosterRun{
		slug:   slug,
		agency: seedAgency(t, pool, slug, "live"),
		fake:   sourcestest.WithRoster(sourcestest.Returning(meetings...), r),
		logs:   &syncBuffer{},
	}
	run.harness = startLogged(t, pool, jobs.Config{
		Registry:       registry(map[string]sources.Adapter{slug: run.fake}),
		AgendaFollowUp: &recordingAgendaFollowUp{},
	}, slog.New(slog.NewJSONHandler(run.logs, nil)))
	return run
}

func (r *rosterRun) rosterJobs(manual bool) []int64 {
	r.t.Helper()
	res, err := r.client.JobList(r.t.Context(),
		river.NewJobListParams().Queues(r.queue).Kinds(jobs.SaveBoardRosterArgs{}.Kind()).First(10000))
	if err != nil {
		r.t.Fatalf("list jobs: %v", err)
	}
	var ids []int64
	for _, j := range res.Jobs {
		var args jobs.SaveBoardRosterArgs
		if err := json.Unmarshal(j.EncodedArgs, &args); err != nil {
			r.t.Fatal(err)
		}
		if args.AgencySlug != r.slug {
			r.t.Errorf("roster job for agency %q, want %q", args.AgencySlug, r.slug)
		}
		if args.Manual == manual {
			ids = append(ids, j.ID)
		}
	}
	return ids
}

func (r *rosterRun) onlyRosterJob(manual bool) int64 {
	r.t.Helper()
	ids := r.rosterJobs(manual)
	if len(ids) != 1 {
		r.t.Fatalf("roster jobs (manual %v) = %d, want 1", manual, len(ids))
	}
	return ids[0]
}

func (r *rosterRun) saveRoster(args jobs.SaveBoardRosterArgs, at time.Time, state string) {
	r.t.Helper()
	args.AgencySlug = r.slug
	res, err := r.client.Insert(r.t.Context(), args, &river.InsertOpts{Queue: r.queue, ScheduledAt: at})
	if err != nil {
		r.t.Fatal(err)
	}
	if res.UniqueSkippedAsDuplicate {
		r.t.Fatalf("roster job %+v skipped as duplicate", args)
	}
	testdb.WaitForJobState(r.t, r.pool, res.Job.ID, state)
}

func assertRoster(t *testing.T, pool *pgxpool.Pool, meetingID uuid.UUID, want ...store.BoardMember) {
	t.Helper()
	got, err := store.New(pool).BoardMembers(t.Context(), meetingID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("board members:\n got %+v\nwant %+v", got, want)
	}
}

func TestCheckSavesTheRosterOfAStartedMeetingOnce(t *testing.T) {
	startsAt := fixedNow.Add(-time.Hour)
	r := newRosterRun(t, roster(observer, chair), boardMeeting("started", startsAt, sources.StatusScheduled))

	r.checkAndWait(r.slug, day(1), "completed")
	testdb.WaitForJobState(t, r.pool, r.onlyRosterJob(false), "completed")
	meetingID := meetingsOf(t, r.pool, r.agency)["started"].ID
	assertRoster(t, r.pool, meetingID, storedChair, storedObserver)
	if reads := r.fake.RosterReads(); len(reads) != 1 || reads[0] != (sourcestest.RosterRead{SourceID: "started", StartsAt: startsAt}) {
		t.Errorf("roster reads = %+v, want one for the meeting", reads)
	}

	r.fake.SetRoster(roster(chair, newcomer))
	r.saveRoster(jobs.SaveBoardRosterArgs{MeetingID: meetingID}, day(2), "completed")
	assertRoster(t, r.pool, meetingID, storedChair, storedObserver)
	if reads := r.fake.RosterReads(); len(reads) != 1 {
		t.Errorf("roster reads after a second scheduled run = %d, want still 1", len(reads))
	}

	testdb.WaitForJobState(t, r.pool, r.manualCheck(r.slug)[0].JobID, "completed")
	testdb.WaitForJobState(t, r.pool, r.onlyRosterJob(true), "completed")
	assertRoster(t, r.pool, meetingID, storedChair, storedNewcomer)

	r.saveRoster(jobs.SaveBoardRosterArgs{MeetingID: meetingID, Manual: true}, time.Time{}, "completed")
	assertRoster(t, r.pool, meetingID, storedChair, storedNewcomer)
}

func TestAFailedRosterLeavesTheMeetingProcessedAndLogsAWarning(t *testing.T) {
	blocked := &fetch.Error{StatusCode: 403, Err: errors.New("blocked by legistar")}
	cases := map[string]struct {
		roster sources.Roster
		err    error
		logged string
	}{
		"blocked":           {err: fmt.Errorf("legistar metro officerecords: %w", blocked), logged: "blocked by legistar"},
		"no roster":         {err: sources.ErrNoRoster, logged: sources.ErrNoRoster.Error()},
		"duplicate members": {roster: roster(chair, chair), logged: "duplicate name"},
		"no members":        {roster: roster(), logged: "no members"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := boardMeeting("started", fixedNow.Add(-time.Hour), sources.StatusScheduled)
			m.AgendaURL = "https://agency.test/started/agenda.txt"
			r := newRosterRun(t, tc.roster, m)
			if tc.err != nil {
				r.fake.FailRoster(tc.err)
			}

			r.checkAndWait(r.slug, day(0), "completed")
			testdb.WaitForJobState(t, r.pool, r.onlyRosterJob(false), "cancelled")
			agendas := r.processAgendaJobs()
			if len(agendas) != 1 {
				t.Fatalf("process agenda jobs = %d, want 1", len(agendas))
			}
			testdb.WaitForJobState(t, r.pool, agendas[0].ID, "completed")
			meeting, ok := meetingsOf(t, r.pool, r.agency)["started"]
			if !ok {
				t.Fatal("the meeting was not saved")
			}
			if n := len(versionsOf(t, r.pool, meeting.ID)); n != 1 {
				t.Errorf("agenda versions = %d, want 1", n)
			}
			assertRoster(t, r.pool, meeting.ID)

			warnings := r.logs.records("board roster not saved")
			if len(warnings) != 1 {
				t.Fatalf("warnings = %v, want one", warnings)
			}
			w := warnings[0]
			if reason, _ := w["error"].(string); w["level"] != "WARN" || w["meeting_id"] != meeting.ID.String() || w["agency_slug"] != r.slug || !strings.Contains(reason, tc.logged) {
				t.Errorf("warning = %v, want the meeting, the agency and %q", w, tc.logged)
			}
		})
	}
}

func TestADayAfterAMissingRosterItIsReadAgain(t *testing.T) {
	r := newRosterRun(t, roster(chair), boardMeeting("started", fixedNow, sources.StatusHeld))
	r.fake.FailRoster(sources.ErrNoRoster)
	r.checkAndWait(r.slug, day(0), "completed")
	testdb.WaitForJobState(t, r.pool, r.onlyRosterJob(false), "cancelled")

	r.fake.SetRoster(roster(chair))
	meetingID := meetingsOf(t, r.pool, r.agency)["started"].ID
	r.saveRoster(jobs.SaveBoardRosterArgs{MeetingID: meetingID}, day(1), "completed")
	assertRoster(t, r.pool, meetingID, storedChair)
}

func TestARetryableRosterFailureIsRetried(t *testing.T) {
	r := newRosterRun(t, roster(chair), boardMeeting("started", fixedNow, sources.StatusHeld))
	r.fake.FailRoster(&fetch.Error{StatusCode: 503, Retryable: true, Err: errors.New("status 503")})

	r.checkAndWait(r.slug, day(0), "completed")
	id := r.onlyRosterJob(false)
	r.waitForError(id)
	r.fake.SetRoster(roster(chair))
	testdb.WaitForJobState(t, r.pool, id, "completed")
	assertRoster(t, r.pool, meetingsOf(t, r.pool, r.agency)["started"].ID, storedChair)
}

func TestAFailedManualReadKeepsTheSavedRoster(t *testing.T) {
	r := newRosterRun(t, roster(chair, observer), boardMeeting("started", fixedNow, sources.StatusHeld))
	r.checkAndWait(r.slug, day(0), "completed")
	testdb.WaitForJobState(t, r.pool, r.onlyRosterJob(false), "completed")
	meetingID := meetingsOf(t, r.pool, r.agency)["started"].ID

	r.fake.FailRoster(sources.ErrNoRoster)
	r.saveRoster(jobs.SaveBoardRosterArgs{MeetingID: meetingID, Manual: true}, time.Time{}, "cancelled")
	assertRoster(t, r.pool, meetingID, storedChair, storedObserver)

	r.fake.SetRoster(roster())
	r.saveRoster(jobs.SaveBoardRosterArgs{MeetingID: meetingID, Manual: true}, time.Time{}, "cancelled")
	assertRoster(t, r.pool, meetingID, storedChair, storedObserver)
}

func TestRosterOfAnUnknownMeetingIsCancelled(t *testing.T) {
	r := newRosterRun(t, roster(chair))
	r.saveRoster(jobs.SaveBoardRosterArgs{MeetingID: uuid.New()}, time.Time{}, "cancelled")
	if reads := r.fake.RosterReads(); len(reads) != 0 {
		t.Errorf("roster read %d times for a meeting that does not exist", len(reads))
	}
}

func TestNoRosterJobForFutureOrCancelledMeetings(t *testing.T) {
	r := newRosterRun(
		t, roster(chair),
		boardMeeting("future", fixedNow.Add(time.Hour), sources.StatusScheduled),
		boardMeeting("cancelled", fixedNow.Add(-time.Hour), sources.StatusCancelled),
	)
	r.checkAndWait(r.slug, day(0), "completed")
	if ids := r.rosterJobs(false); len(ids) != 0 {
		t.Errorf("roster jobs = %d, want none", len(ids))
	}
	testdb.WaitForJobState(t, r.pool, r.manualCheck(r.slug)[0].JobID, "completed")
	if ids := r.rosterJobs(true); len(ids) != 0 {
		t.Errorf("manual roster jobs = %d, want none", len(ids))
	}
}

func TestNoRosterJobForAnAgencyWithoutARosterReader(t *testing.T) {
	pool := testdb.Pool(t)
	slug := "jobs-test-no-roster-" + randomSuffix(t)
	agency := seedAgency(t, pool, slug, "live")
	h := start(t, pool, jobs.Config{
		Registry: registry(map[string]sources.Adapter{slug: sourcestest.Returning(boardMeeting("started", fixedNow, sources.StatusHeld))}),
		Enabled:  func(_ context.Context, key featureflags.Key) bool { return key == featureflags.CheckAgencies },
	})
	h.checkAndWait(slug, day(0), "completed")
	if _, ok := meetingsOf(t, pool, agency)["started"]; !ok {
		t.Fatal("the meeting was not saved")
	}
	if ids := (&rosterRun{harness: h, slug: slug}).rosterJobs(false); len(ids) != 0 {
		t.Errorf("roster jobs = %d, want none", len(ids))
	}
}
