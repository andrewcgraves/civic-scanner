package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

func TestLAMetroIsRegisteredAsALegistarAdapter(t *testing.T) {
	fake := fetchtest.Returning("[]")
	now := time.Date(2026, 11, 17, 13, 0, 0, 0, time.UTC)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

	adapter, ok := registry.Lookup("la-metro")
	if !ok {
		t.Fatalf("no adapter for la-metro; registered: %v", registry.Slugs())
	}
	if _, err := adapter.Meetings(t.Context(), sources.Window{From: now, To: now.AddDate(0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	calls := fake.Calls()
	if len(calls) != 1 || !strings.HasPrefix(calls[0].URL, "https://webapi.legistar.com/v1/metro/events?") {
		t.Errorf("requests = %+v, want one to the metro Legistar events API", calls)
	}
}

func TestAgenciesRegisteredAsLegistarAdaptersForTheBoardOnly(t *testing.T) {
	for _, slug := range []string{"lossan", "octa"} {
		t.Run(slug, func(t *testing.T) {
			fake := fetchtest.Returning("[]")
			now := time.Date(2026, 11, 17, 13, 0, 0, 0, time.UTC)
			registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

			adapter, ok := registry.Lookup(slug)
			if !ok {
				t.Fatalf("no adapter for %s; registered: %v", slug, registry.Slugs())
			}
			if _, err := adapter.Meetings(t.Context(), sources.Window{From: now, To: now.AddDate(0, 0, 1)}); err != nil {
				t.Fatal(err)
			}
			calls := fake.Calls()
			if len(calls) != 1 || !strings.HasPrefix(calls[0].URL, "https://webapi.legistar.com/v1/"+slug+"/events?") || !strings.Contains(calls[0].URL, "%28EventBodyId+eq+138%29") {
				t.Errorf("requests = %+v, want one to the %s Legistar events API for body 138", calls, slug)
			}
		})
	}
}

func TestOnlyLAMetroAndOCTASupplyARoster(t *testing.T) {
	registry := sources.NewRegistry(sources.Deps{Fetcher: fetchtest.Returning("[]"), Clock: sourcestest.NewClock(time.Now())}, adapters)
	var got []string
	for _, slug := range registry.Slugs() {
		if _, ok := registry.RosterReader(slug); ok {
			got = append(got, slug)
		}
	}
	slices.Sort(got)
	if want := []string{"la-metro", "octa"}; !slices.Equal(got, want) {
		t.Errorf("agencies with a roster = %v, want %v", got, want)
	}
}

func TestMetrolinkIsRegisteredAsAGranicusAdapter(t *testing.T) {
	fake := fetchtest.Returning(`<rss version="2.0"><channel></channel></rss>`)
	now := time.Date(2026, 11, 18, 13, 0, 0, 0, time.UTC)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

	adapter, ok := registry.Lookup("metrolink")
	if !ok {
		t.Fatalf("no adapter for metrolink; registered: %v", registry.Slugs())
	}
	if _, err := adapter.Meetings(t.Context(), sources.Window{From: now, To: now.AddDate(0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	calls := fake.Calls()
	if len(calls) != 2 || !strings.HasPrefix(calls[0].URL, "https://metrolink.granicus.com/ViewPublisherRSS.php?view_id=8&") {
		t.Errorf("requests = %+v, want two to the Metrolink Granicus feeds", calls)
	}
}

func TestRCTCIsRegisteredForTheMeetingsPageAndItsCastusListing(t *testing.T) {
	page := `<table><tr><th>DATE &amp; TIME</th><th>MEETING</th></tr><tr><td>NOVEMBER 10, 2026 &#8211; 9:30 AM</td><td><a href="https://www.rctc.org/november2026agenda">COMMISSION MEETING</a></td></tr></table>`
	listing := `{"videos":[{"_id":"6af62b4f05fc227eedc662d8","date":"2026-11-12T20:46:03.191Z","access":"open","metadata":{"filename":"RCTC General Commission 11/10/2026 Meeting"}}]}`
	fake := &fetchtest.Fake{Respond: func(req fetch.Request) (fetch.Response, error) {
		if strings.HasPrefix(req.URL, "https://2kbyogxrg4.execute-api.us-west-2.amazonaws.com/") {
			return fetch.Response{Status: 200, ContentType: "application/json", Body: []byte(listing), FinalURL: req.URL}, nil
		}
		return fetch.Response{Status: 200, ContentType: "text/html", Body: []byte(page), FinalURL: req.URL}, nil
	}}
	now := time.Date(2026, 11, 19, 13, 0, 0, 0, time.UTC)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

	adapter, ok := registry.Lookup("rctc")
	if !ok {
		t.Fatalf("no adapter for rctc; registered: %v", registry.Slugs())
	}
	got, err := adapter.Meetings(t.Context(), sources.Window{From: now.AddDate(0, 0, -30), To: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SourceID != "commission-meeting/2026-11" || got[0].Status != sources.StatusHeld ||
		got[0].RecordingURL != "https://dlttx48mxf9m3.cloudfront.net/outputs/6af62b4f05fc227eedc662d8/Default/HLS/out.m3u8" {
		t.Errorf("meetings = %+v, want the November commission meeting, held, with its video", got)
	}
	calls := fake.Calls()
	if len(calls) != 2 || calls[0].URL != "https://www.rctc.org/meetings-and-agendas/" || !strings.HasPrefix(calls[1].URL, "https://2kbyogxrg4.execute-api.us-west-2.amazonaws.com/") {
		t.Errorf("requests = %+v, want the RCTC meetings page and then the Castus listing", calls)
	}
}

func TestVCTCIsRegisteredForTheCommissionPostsAndItsYouTubeFeed(t *testing.T) {
	fake := &fetchtest.Fake{Respond: func(req fetch.Request) (fetch.Response, error) {
		if strings.HasPrefix(req.URL, "https://www.youtube.com/") {
			return fetch.Response{Status: 200, ContentType: "text/xml", Body: []byte(`<feed xmlns="http://www.w3.org/2005/Atom"></feed>`), FinalURL: req.URL}, nil
		}
		return fetch.Response{Status: 200, ContentType: "application/json", Body: []byte("[]"), FinalURL: req.URL}, nil
	}}
	now := time.Date(2026, 11, 18, 13, 0, 0, 0, time.UTC)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

	adapter, ok := registry.Lookup("vctc")
	if !ok {
		t.Fatalf("no adapter for vctc; registered: %v", registry.Slugs())
	}
	if _, err := adapter.Meetings(t.Context(), sources.Window{From: now, To: now.AddDate(0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, c := range fake.Calls() {
		urls = append(urls, c.URL)
	}
	if len(urls) != 2 || !strings.HasPrefix(urls[0], "https://www.goventura.org/wp-json/wp/v2/meeting?") || !strings.Contains(urls[0], "meeting_type=25%2C33") ||
		urls[1] != "https://www.youtube.com/feeds/videos.xml?channel_id=UCer8W37pepfQH8mhDbTBRjg" {
		t.Errorf("requests = %q, want the goventura.org meeting posts of types 25 and 33, then the VCTC channel feed", urls)
	}
}

func TestSANDAGIsRegisteredAsAnEscribeAdapter(t *testing.T) {
	fake := fetchtest.Returning(`{"d":[]}`)
	now := time.Date(2026, 12, 30, 13, 0, 0, 0, time.UTC)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

	adapter, ok := registry.Lookup("sandag")
	if !ok {
		t.Fatalf("no adapter for sandag; registered: %v", registry.Slugs())
	}
	if _, err := adapter.Meetings(t.Context(), sources.Window{From: now, To: now.AddDate(0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].URL != "https://pub-sandag.escribemeetings.com/MeetingsCalendarView.aspx/GetCalendarMeetings" {
		t.Errorf("requests = %+v, want one to the SANDAG eSCRIBE calendar", calls)
	}
}

func TestSBCTAIsRegisteredAsAPrimeGovAdapter(t *testing.T) {
	fake := fetchtest.Returning("[]")
	now := time.Date(2026, 11, 19, 13, 0, 0, 0, time.UTC)
	registry := sources.NewRegistry(sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(now)}, adapters)

	adapter, ok := registry.Lookup("sbcta")
	if !ok {
		t.Fatalf("no adapter for sbcta; registered: %v", registry.Slugs())
	}
	if _, err := adapter.Meetings(t.Context(), sources.Window{From: now.AddDate(0, 0, -30), To: now.AddDate(0, 0, 90)}); err != nil {
		t.Fatal(err)
	}
	calls := fake.Calls()
	if len(calls) != 2 || calls[0].URL != "https://sbcta.primegov.com/api/v2/PublicPortal/ListUpcomingMeetings" ||
		calls[1].URL != "https://sbcta.primegov.com/api/v2/PublicPortal/ListArchivedMeetings?year=2026" {
		t.Errorf("requests = %+v, want the SBCTA PrimeGov upcoming and 2026 archived lists", calls)
	}
}
