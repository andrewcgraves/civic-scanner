package escribe_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/escribe"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

type entry map[string]any

type doc struct {
	Type, Format, Title string
	URL                 string `json:"Url"`
}

const (
	past   = "2026/12/11 09:00:00"
	future = "2027/01/08 09:00:00"
)

var (
	agendaPDF    = doc{"Agenda", ".pdf", "Agenda (PDF)", "/FileStream.ashx?DocumentId=1"}
	agendaHTML   = doc{"Agenda", "HTML", "Agenda (HTML)", "/Meeting.aspx?Id=a&Agenda=Agenda&lang=English"}
	postAgenda   = doc{"PostAgenda", "HTML", "Post Agenda (HTML)", "/Meeting.aspx?Id=a&Agenda=PostAgenda&lang=English"}
	minutesPDF   = doc{"PostMinutes", ".pdf", "Minutes (PDF)", "/FileStream.ashx?DocumentId=2"}
	video        = doc{"Video", "Video", "Video", "https://www.youtube.com/watch?v=x&t=7s"}
	cancellation = doc{"AdditionalDocuments", ".pdf", "Cancellation Notice", "/FileStream.ashx?DocumentId=3"}
)

func board(id, start string, docs ...doc) entry {
	return entry{"ID": id, "MeetingName": "Board of Directors", "MeetingType": "Board of Directors", "StartDate": start, "MeetingDocumentLink": docs}
}

func (e entry) with(field string, value any) entry {
	e[field] = value
	return e
}

func calendar(t *testing.T, entries ...any) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"d": entries})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func one(t *testing.T, e entry) (sources.Meeting, string) {
	t.Helper()
	got, logs, err := check(t, calendar(t, e), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d meetings, want 1: %+v", len(got), got)
	}
	return got[0], logs
}

func ids(meetings []sources.Meeting) string {
	out := make([]string, len(meetings))
	for i, m := range meetings {
		out[i] = m.SourceID
	}
	return strings.Join(out, ",")
}

func TestStatusPageAndLinksFollowTheDocuments(t *testing.T) {
	const agenda = documentURL + "1"
	page := meetingPage("a")
	cases := map[string]struct {
		start string
		docs  []doc
		want  sources.Meeting
	}{
		"past without evidence":      {past, []doc{agendaPDF}, sources.Meeting{Status: sources.StatusScheduled, PageURL: portalURL, AgendaURL: agenda}},
		"past with a video":          {past, []doc{agendaPDF, video}, sources.Meeting{Status: sources.StatusHeld, PageURL: portalURL, AgendaURL: agenda, RecordingURL: video.URL}},
		"past with a post agenda":    {past, []doc{agendaPDF, postAgenda}, sources.Meeting{Status: sources.StatusHeld, PageURL: page, AgendaURL: agenda}},
		"past with minutes":          {past, []doc{minutesPDF}, sources.Meeting{Status: sources.StatusHeld, PageURL: portalURL}},
		"future with a video":        {future, []doc{agendaPDF, video}, sources.Meeting{Status: sources.StatusScheduled, PageURL: portalURL, AgendaURL: agenda}},
		"future with an HTML agenda": {future, []doc{agendaHTML, agendaPDF}, sources.Meeting{Status: sources.StatusScheduled, PageURL: page, AgendaURL: agenda}},
		"HTML agenda alone":          {future, []doc{agendaHTML}, sources.Meeting{Status: sources.StatusScheduled, PageURL: page}},
		"cancelled after its agenda": {past, []doc{agendaPDF, video, cancellation}, sources.Meeting{Status: sources.StatusCancelled, PageURL: portalURL, AgendaURL: agenda}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, _ := one(t, board("a", c.start, c.docs...))
			c.want.SourceID, c.want.Title, c.want.StartsAt = got.SourceID, got.Title, got.StartsAt
			assertMeetings(t, []sources.Meeting{got}, []sources.Meeting{c.want})
		})
	}
}

func TestOnlyACancellationNoticeCancelsAMeeting(t *testing.T) {
	cases := map[string]sources.Status{
		"Cancellation Notice":                                        sources.StatusCancelled,
		"Cancelation Notice ":                                        sources.StatusCancelled,
		"CANCELLATION  NOTICE - TC 12182026":                         sources.StatusCancelled,
		"Aviso de cancelación - PSC 09182026":                        sources.StatusCancelled,
		"Aviso de cancelacio\u0301n":                                 sources.StatusCancelled,
		"Notice of Cancellation_11.24.26":                            sources.StatusCancelled,
		"Notice of Cancellation of Joint STA and SSG Board Meeting ": sources.StatusCancelled,
		"Cancellation of Contract 5004321":                           sources.StatusScheduled,
		"Item 4 - Lease Cancellation":                                sources.StatusScheduled,
		"Emailed Public Comments - BOD 12112026_Redacted":            sources.StatusScheduled,
	}
	for title, want := range cases {
		got, _ := one(t, board("a", future, doc{"AdditionalDocuments", ".pdf", title, "/FileStream.ashx?DocumentId=3"}))
		if got.Status != want {
			t.Errorf("%q: status %s, want %s", title, got.Status, want)
		}
	}
	if got, _ := one(t, board("a", future, doc{"Agenda", ".pdf", "Cancellation Notice", "/FileStream.ashx?DocumentId=3"})); got.Status != sources.StatusScheduled {
		t.Errorf("an agenda titled as a notice: status %s, want scheduled", got.Status)
	}
}

func TestMeetingTypesMatchExactlyIgnoringCaseAndSpacing(t *testing.T) {
	kinds := map[string]string{
		"special": "board of  directors - SPECIAL meeting ",
		"session": "Board of Directors - Special Session",
		"retreat": "Board of Directors - Retreat",
		"working": "Working Group of the Board of Directors",
	}
	entries := []any{board("board", future)}
	for id, kind := range kinds {
		entries = append(entries, board(id, future).with("MeetingType", kind))
	}
	got, logs, err := check(t, calendar(t, entries...), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	if ids(got) != "board,session,special" {
		t.Errorf("meetings %s, want board,session,special", ids(got))
	}
	if !strings.Contains(logs, "meeting=retreat") || strings.Contains(logs, "meeting=working") {
		t.Errorf("want the new kind of board meeting logged, and only that:\n%s", logs)
	}
}

func TestMeetingsOutsideTheWindowAreLeftOut(t *testing.T) {
	window := checkWindow(recordedAt)
	at := func(moment time.Time) string {
		pacific, err := time.LoadLocation("America/Los_Angeles")
		if err != nil {
			t.Fatal(err)
		}
		return moment.In(pacific).Format("2006/01/02 15:04:05")
	}
	got, _, err := check(t, calendar(t,
		board("after", at(window.To.Add(time.Minute))),
		board("last", at(window.To)),
		board("first", at(window.From)),
		board("before", at(window.From.Add(-time.Minute))),
	), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	if ids(got) != "first,last" {
		t.Errorf("meetings %s, want first,last", ids(got))
	}
}

func TestACalendarWithoutAFollowedTypeWarnsAndIsEmpty(t *testing.T) {
	got, logs, err := check(t, calendar(t, board("a", future).with("MeetingType", "Governing Board")), recordedAt)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v; want no meetings and no error", got, err)
	}
	if !strings.Contains(logs, "level=WARN") {
		t.Errorf("no warning that the type may have been renamed:\n%s", logs)
	}
}

func TestUnreadableAndRepeatedMeetingsAreSkippedWithAWarning(t *testing.T) {
	got, logs, err := check(t, calendar(t,
		"not an object",
		nil,
		board("a", future),
		board("a", past),
		board("number", future).with("MeetingName", 7),
		board(" ", future),
		board("nameless", future).with("MeetingName", " "),
		board("dateless", "TBD"),
		board("b", future).with("MeetingDocumentLink", nil),
	), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	if ids(got) != "a,b" || !got[0].StartsAt.Equal(time.Date(2027, 1, 8, 17, 0, 0, 0, time.UTC)) {
		t.Errorf("meetings = %+v, want the first a and b", got)
	}
	if n := strings.Count(logs, "level=WARN"); n != 7 {
		t.Errorf("%d warnings, want one for each of the 7 skipped entries:\n%s", n, logs)
	}
}

func TestABadDocumentLinkIsDroppedAndTheMeetingKept(t *testing.T) {
	for _, bad := range []string{"", " ", "https://", "ftp://files.test/a.pdf", "javascript:alert(1)", "/%zz", "//user@/a.pdf"} {
		t.Run(bad, func(t *testing.T) {
			agenda, recording := agendaPDF, video
			agenda.URL, recording.URL = bad, bad
			got, logs := one(t, board("a", past, agenda, recording))
			if got.AgendaURL != "" || got.RecordingURL != "" || got.Status != sources.StatusHeld {
				t.Errorf("meeting = %+v, want it held without links", got)
			}
			if n := strings.Count(logs, "level=WARN"); n != 2 {
				t.Errorf("%d warnings, want 2:\n%s", n, logs)
			}
		})
	}
}

func TestMalformedResponsesArePermanent(t *testing.T) {
	committee := board("c", future).with("MeetingType", "Audit Committee")
	cases := map[string]string{
		"html error page":             "<!DOCTYPE html><title>Error</title>",
		"no meeting list":             `{"Message":"Invalid web service call"}`,
		"null meeting list":           `{"d":null}`,
		"null":                        `null`,
		"meeting list is text":        `{"d":"[]"}`,
		"nothing decodes":             `{"d":[1,"x"]}`,
		"every board date unreadable": calendar(t, board("a", "TBD"), committee),
		"every board id changed kind": calendar(t, board("a", future).with("ID", 7), committee),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			got, _, err := check(t, body, recordedAt)
			if !errors.Is(err, escribe.ErrMalformed) || sources.Retryable(err) || got != nil {
				t.Errorf("got %+v, %v; want a permanent ErrMalformed", got, err)
			}
		})
	}
}

func TestFetchErrorsKeepTheirRetryability(t *testing.T) {
	for _, retryable := range []bool{true, false} {
		failure := &fetch.Error{Retryable: retryable, Err: errors.New("failed")}
		a, err := escribe.New(escribe.SANDAG, sources.Deps{Fetcher: fetchtest.Failing(failure), Clock: sourcestest.NewClock(recordedAt)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Meetings(t.Context(), checkWindow(recordedAt)); !errors.Is(err, failure) || sources.Retryable(err) != retryable {
			t.Errorf("err = %v, want the fetch error with retryable %v", err, retryable)
		}
	}
}

func TestInvalidConfigs(t *testing.T) {
	cases := map[string]func(*escribe.Config){
		"no host":            func(c *escribe.Config) { c.Host = "" },
		"host off escribe":   func(c *escribe.Config) { c.Host = "pub-sandag.example.com" },
		"host lookalike":     func(c *escribe.Config) { c.Host = "evilescribemeetings.com" },
		"host suffix":        func(c *escribe.Config) { c.Host = "pub-sandag.escribemeetings.com.evil.example" },
		"host case":          func(c *escribe.Config) { c.Host = "pub-SANDAG.escribemeetings.com" },
		"host with scheme":   func(c *escribe.Config) { c.Host = "https://pub-sandag.escribemeetings.com" },
		"host with path":     func(c *escribe.Config) { c.Host = "pub-sandag.escribemeetings.com/x" },
		"no meeting types":   func(c *escribe.Config) { c.MeetingTypes = nil },
		"blank meeting type": func(c *escribe.Config) { c.MeetingTypes = []string{"Board of Directors", " "} },
		"no time zone":       func(c *escribe.Config) { c.TimeZone = "" },
		"bad time zone":      func(c *escribe.Config) { c.TimeZone = "Pacific/Nowhere" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := escribe.SANDAG
			mutate(&cfg)
			if _, err := escribe.New(cfg, sources.Deps{}); !errors.Is(err, escribe.ErrInvalidConfig) {
				t.Errorf("New: err = %v, want ErrInvalidConfig", err)
			}
			defer func() {
				if recover() == nil {
					t.Error("Constructor did not panic")
				}
			}()
			escribe.Constructor(cfg)
		})
	}
}
