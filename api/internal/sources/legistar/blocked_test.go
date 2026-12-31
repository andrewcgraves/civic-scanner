package legistar_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/legistar"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

var blockedAt = time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)

func blockedAdapter(t *testing.T, cfg legistar.Config, now time.Time, rawPage []byte) *legistar.Adapter {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Access Denied", http.StatusForbidden)
	})
	mux.HandleFunc("POST /v2/scrape", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL     string   `json:"url"`
			Formats []string `json:"formats"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode scrape request: %v", err)
		}
		data := map[string]any{"metadata": map[string]any{"statusCode": http.StatusOK, "url": req.URL}}
		if slices.Contains(req.Formats, "rawHtml") {
			data["rawHtml"] = string(rawPage)
		} else {
			data["markdown"] = `https://octa.legistar1.com/octa/meetings/2026/12/2908\_A\_Board\_26-12-14\_Agenda.pdf2026-12-10T20:12:28.47710FINAL138Board`
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data}); err != nil {
			t.Errorf("encode scrape response: %v", err)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	cfg.BaseURL = server.URL
	fetcher := fetch.New(config.Fetch{
		UserAgent:        "test",
		Timeout:          5 * time.Second,
		MaxBytes:         1 << 20,
		MaxRedirects:     1,
		FirecrawlAPIKey:  config.NewSecret("key"),
		FirecrawlBaseURL: server.URL,
		FirecrawlTimeout: 5 * time.Second,
	}, fetch.AllowAddress(netip.Addr.IsLoopback))
	a, err := legistar.New(cfg, sources.Deps{Fetcher: fetcher, Clock: sourcestest.NewClock(now)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func meetingsWhileLegistarBlocksUs(t *testing.T, cfg legistar.Config, now time.Time, rawPage []byte) []sources.Meeting {
	t.Helper()
	got, err := blockedAdapter(t, cfg, now, rawPage).Meetings(t.Context(), checkWindow(now))
	if err != nil {
		t.Fatal(err)
	}
	if err := sources.Validate(got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestOCTABoardMeetingsArriveWhenLegistarBlocksDirectRequests(t *testing.T) {
	got := meetingsWhileLegistarBlocksUs(t, legistar.OCTA, blockedAt, fixture(t, "octa_board_events.xml"))
	assertMeetings(t, got, []sources.Meeting{{
		SourceID:          "2908",
		Title:             "Board",
		StartsAt:          time.Date(2026, 12, 14, 17, 30, 0, 0, time.UTC),
		Status:            sources.StatusHeld,
		PageURL:           octaPage(2908),
		AgendaURL:         "https://octa.legistar1.com/octa/meetings/2026/12/2908_A_Board_26-12-14_Agenda.pdf",
		AgendaPublishedAt: time.Date(2026, 12, 10, 20, 12, 28, 477_000_000, time.UTC),
		RecordingURL:      "https://octa.granicus.com/MediaPlayer.php?view_id=2&clip_id=3363",
	}})
}

func TestLAMetroBoardMeetingsArriveWhenLegistarBlocksDirectRequests(t *testing.T) {
	got := meetingsWhileLegistarBlocksUs(t, legistar.LAMetro, blockedAt, fixture(t, "metro_board_events.xml"))
	assertMeetings(t, got, []sources.Meeting{
		{
			SourceID:          "3555",
			Title:             "Board of Directors - Regular Board Meeting",
			StartsAt:          time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC),
			Status:            sources.StatusHeld,
			PageURL:           metroPage("3555"),
			AgendaURL:         "https://metro.legistar1.com/metro/meetings/2026/12/3555_A_Board_of_Directors_-_Regular_Board_Meeting_26-12-03_Agenda.pdf",
			AgendaPublishedAt: time.Date(2026, 12, 1, 22, 38, 36, 240_000_000, time.UTC),
			RecordingURL:      metroClip("4353"),
		},
		{
			SourceID: "3666",
			Title:    "Board of Directors - Special Board Meeting",
			StartsAt: time.Date(2027, 1, 20, 17, 0, 0, 0, time.UTC),
			Status:   sources.StatusCancelled,
			PageURL:  metroPage("3666"),
		},
	})
}

func TestXMLEventsAreReadOneByOne(t *testing.T) {
	good := string(fixture(t, "octa_board_events.xml"))
	unreadable := "<GranicusEvent><EventId>one</EventId></GranicusEvent>"
	page := strings.Replace(good, "<GranicusEvent>", unreadable+"<GranicusEvent>", 1)
	got := meetingsWith(t, legistar.OCTA, serving([]byte(page)))
	if len(got) != 1 || got[0].SourceID != "2908" {
		t.Errorf("meetings = %+v, want only 2908", got)
	}
}

func TestAnEmptyXMLListHasNoMeetings(t *testing.T) {
	body := `<ArrayOfGranicusEvent xmlns="http://schemas.datacontract.org/2004/07/LegistarWebAPI.Models.v1" />`
	if got := meetingsWith(t, legistar.OCTA, serving([]byte(body))); len(got) != 0 {
		t.Errorf("meetings = %+v, want none", got)
	}
}
