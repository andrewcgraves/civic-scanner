//go:build integration

package jobs_test

import (
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func TestReportStaleAgenciesAlertsOncePerSlot(t *testing.T) {
	pool := testdb.Pool(t)
	suffix := randomSuffix(t)
	stale, alsoStale, fresh, unadapted := "jobs-test-stale-a-"+suffix, "jobs-test-stale-b-"+suffix, "jobs-test-stale-fresh-"+suffix, "jobs-test-stale-unadapted-"+suffix
	for slug, age := range map[string]time.Duration{stale: 21 * 24 * time.Hour, alsoStale: 49 * time.Hour, fresh: 47 * time.Hour, unadapted: 21 * 24 * time.Hour} {
		setLastChecked(t, pool, seedAgency(t, pool, slug, "live"), fixedNow.Add(-age))
	}
	alerter := &collectingAlerter{}
	h := start(t, pool, jobs.Config{Alerter: alerter, Registry: registry(map[string]sources.Adapter{
		stale: sourcestest.Returning(), alsoStale: sourcestest.Returning(), fresh: sourcestest.Returning(),
	})})

	args := jobs.ReportStaleAgenciesArgs{Slot: fixedNow}
	res, err := h.client.Insert(t.Context(), args, &river.InsertOpts{Queue: h.queue})
	if err != nil {
		t.Fatal(err)
	}
	testdb.WaitForJobState(t, pool, res.Job.ID, "completed")

	alerts := alerter.sent()
	if len(alerts) != 1 || alerts[0].Value != stale+","+alsoStale {
		t.Fatalf("alerts = %+v, want one naming %s and %s", alerts, stale, alsoStale)
	}

	again, err := h.client.Insert(t.Context(), args, &river.InsertOpts{Queue: h.queue})
	if err != nil {
		t.Fatal(err)
	}
	if !again.UniqueSkippedAsDuplicate {
		t.Error("a second report for the same slot was not skipped")
	}
}
