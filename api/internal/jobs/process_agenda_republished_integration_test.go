//go:build integration

package jobs_test

import (
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
)

func (r *refreshRun) expectReads(label string, d refreshDay, agendaURL string, reads int) {
	r.t.Helper()
	if len(d.enqueued) != 1 || d.enqueued[0] != agendaURL {
		r.t.Errorf("%s: enqueued %v, want only %s", label, d.enqueued, agendaURL)
	}
	if d.fetched[agendaURL] != reads {
		r.t.Errorf("%s: fetched %d times, want %d", label, d.fetched[agendaURL], reads)
	}
}

func (r *refreshRun) expectVersions(label, sourceID string, count int, publishedAt time.Time) {
	r.t.Helper()
	versions := versionsOf(r.t, r.pool, meetingsOf(r.t, r.pool, r.agency)[sourceID].ID)
	if len(versions) != count || versions[0].SourcePublishedAt != publishedAt {
		r.t.Errorf("%s: versions = %+v, want %d, the latest published at %s", label, versions, count, publishedAt)
	}
}

func TestDailyCheckReadsAnAgendaAgainOnlyWhenTheSourceRepublishesIt(t *testing.T) {
	r, _ := newRefreshRun(t, jobs.Config{})
	posted := fixedNow.AddDate(0, 0, -1).Add(827 * time.Millisecond)
	revised := posted.AddDate(0, 0, 3)
	reposted := revised.AddDate(0, 0, 2)
	m := pastMeeting("republished", fixedNow.AddDate(0, 0, 20), sources.StatusScheduled)
	m.AgendaPublishedAt = posted
	r.site.serve(m.AgendaURL, agendaV1)

	r.expectReads("first sight", r.day(0, false, m), m.AgendaURL, 1)
	r.expectVersions("first sight", m.SourceID, 1, posted)
	r.expectReads("same published time", r.day(1, false, m), m.AgendaURL, 0)
	skips := r.logs.records("agenda skipped: not republished")
	if len(skips) != 1 || skips[0]["level"] != "INFO" || skips[0]["skipped_unchanged"] != true || skips[0]["agenda_url"] != m.AgendaURL {
		t.Errorf("skips logged = %v, want one at info for %s", skips, m.AgendaURL)
	}

	r.site.serve(m.AgendaURL, agendaV2)
	m.AgendaPublishedAt = revised
	r.expectReads("republished with new text", r.day(2, false, m), m.AgendaURL, 1)
	r.expectVersions("republished with new text", m.SourceID, 2, revised)
	r.expectReads("the revision again", r.day(3, false, m), m.AgendaURL, 0)

	m.AgendaPublishedAt = reposted
	r.expectReads("republished with the same text", r.day(4, false, m), m.AgendaURL, 1)
	r.expectVersions("republished with the same text", m.SourceID, 2, reposted)
	r.expectReads("the same text again", r.day(5, false, m), m.AgendaURL, 0)
}

func TestManualCheckReadsAnAgendaTheSourceHasNotRepublished(t *testing.T) {
	r, _ := newRefreshRun(t, jobs.Config{})
	m := pastMeeting("manual", fixedNow.AddDate(0, 0, 20), sources.StatusScheduled)
	m.AgendaPublishedAt = fixedNow.AddDate(0, 0, -1)
	r.site.serve(m.AgendaURL, agendaV1)

	r.expectReads("first sight", r.day(0, false, m), m.AgendaURL, 1)
	r.expectReads("manual", r.day(0, true, m), m.AgendaURL, 1)
	r.expectReads("manual again", r.day(1, true, m), m.AgendaURL, 1)
	r.expectReads("scheduled after the manual checks", r.day(1, false, m), m.AgendaURL, 0)
}

func TestDailyCheckReadsAnAgendaWithoutAPublishedTimeEveryDay(t *testing.T) {
	r, _ := newRefreshRun(t, jobs.Config{})
	m := pastMeeting("unknown", fixedNow.AddDate(0, 0, 20), sources.StatusScheduled)
	r.site.serve(m.AgendaURL, agendaV1)

	for n := range 3 {
		r.expectReads("daily", r.day(n, false, m), m.AgendaURL, 1)
	}
	r.expectVersions("daily", m.SourceID, 1, time.Time{})
}
