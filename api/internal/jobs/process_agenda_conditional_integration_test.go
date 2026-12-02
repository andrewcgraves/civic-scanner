//go:build integration

package jobs_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/extract/extracttest"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

var agendaModified = time.Date(2026, 11, 20, 8, 30, 0, 0, time.UTC)

type agendaHost struct {
	mu          sync.Mutex
	etag        string
	body        []byte
	conditional bool
	downloads   int
	notModified int
}

func (h *agendaHost) serve(lines []string, etag string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.body, h.etag = extracttest.Lines(lines...), etag
}

func (h *agendaHost) counts() (downloads, notModified int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.downloads, h.notModified
}

func (h *agendaHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	w.Header().Set("ETag", h.etag)
	w.Header().Set("Content-Type", "application/pdf")
	if !h.conditional {
		h.downloads++
		_, _ = w.Write(h.body)
		return
	}
	status := &statusWriter{ResponseWriter: w, code: http.StatusOK}
	http.ServeContent(status, r, "agenda.pdf", agendaModified, strings.NewReader(string(h.body)))
	if status.code == http.StatusNotModified {
		h.notModified++
	} else {
		h.downloads++
	}
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func conditionalHarness(t *testing.T, host *agendaHost) (*harness, *syncBuffer, string) {
	t.Helper()
	srv := httptest.NewServer(host)
	t.Cleanup(srv.Close)
	logs := &syncBuffer{}
	h := startLogged(t, testdb.Pool(t), jobs.Config{
		Fetcher: fetch.NewPlain(config.Fetch{UserAgent: "CivicScanner/test", Timeout: 10 * time.Second, MaxBytes: 1 << 20, MaxRedirects: 5},
			fetch.AllowAddress(netip.Addr.IsLoopback)),
	}, slog.New(slog.NewTextHandler(logs, nil)))
	return h, logs, srv.URL + "/agenda.pdf"
}

func TestProcessAgendaSkipsAnAgendaTheHostReportsUnchanged(t *testing.T) {
	host := &agendaHost{conditional: true}
	host.serve(agendaV1, `"v1"`)
	h, logs, agendaURL := conditionalHarness(t, host)
	meeting := seedMeeting(t, h.pool, seedAgency(t, h.pool, "jobs-test-conditional-"+randomSuffix(t), "live"), "conditional")

	testdb.WaitForJobState(t, h.pool, h.processAgenda(meeting.ID, agendaURL, day(2)), "completed")
	versions := versionsOf(t, h.pool, meeting.ID)
	if len(versions) != 1 || versions[0].ETag != `"v1"` || versions[0].LastModified != agendaModified.Format(http.TimeFormat) {
		t.Fatalf("versions after the first fetch = %+v, want one with the host's validators", versions)
	}

	testdb.WaitForJobState(t, h.pool, h.processAgenda(meeting.ID, agendaURL, day(1)), "completed")
	if downloads, notModified := host.counts(); downloads != 1 || notModified != 1 {
		t.Errorf("downloads = %d, not modified = %d, want 1 and 1", downloads, notModified)
	}
	if got := versionsOf(t, h.pool, meeting.ID); len(got) != 1 || !got[0].UpdatedAt.Equal(versions[0].UpdatedAt) {
		t.Errorf("versions after a 304 = %+v, want the first version untouched", got)
	}
	if !strings.Contains(logs.String(), `msg="agenda skipped: not modified"`) || !strings.Contains(logs.String(), "skipped_unchanged=true") {
		t.Errorf("no skipped-unchanged log:\n%s", logs)
	}

	host.serve(agendaV2, `"v2"`)
	testdb.WaitForJobState(t, h.pool, h.processAgenda(meeting.ID, agendaURL, day(0)), "completed")
	if downloads, _ := host.counts(); downloads != 2 {
		t.Errorf("downloads = %d after the agenda changed, want 2", downloads)
	}
	if got := versionsOf(t, h.pool, meeting.ID); len(got) != 2 || got[0].Version != 2 || got[0].ETag != `"v2"` {
		t.Errorf("versions after the change = %+v, want version 2 with etag v2", got)
	}
}

func TestProcessAgendaDownloadsAsBeforeWhenTheHostIgnoresConditionalRequests(t *testing.T) {
	host := &agendaHost{}
	host.serve(agendaV1, `"v1"`)
	h, logs, agendaURL := conditionalHarness(t, host)
	meeting := seedMeeting(t, h.pool, seedAgency(t, h.pool, "jobs-test-unconditional-"+randomSuffix(t), "live"), "unconditional")

	testdb.WaitForJobState(t, h.pool, h.processAgenda(meeting.ID, agendaURL, day(1)), "completed")
	testdb.WaitForJobState(t, h.pool, h.processAgenda(meeting.ID, agendaURL, day(0)), "completed")
	if downloads, notModified := host.counts(); downloads != 2 || notModified != 0 {
		t.Errorf("downloads = %d, not modified = %d, want 2 and 0", downloads, notModified)
	}
	if got := versionsOf(t, h.pool, meeting.ID); len(got) != 1 || got[0].ETag != `"v1"` {
		t.Errorf("versions = %+v, want one unchanged version", got)
	}
	if strings.Contains(logs.String(), "skipped_unchanged") {
		t.Errorf("logged a skip for a host that ignores conditional requests:\n%s", logs)
	}
}
