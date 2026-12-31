package escribe_test

import (
	"bytes"
	"io/fs"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/escribe"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

var recordedAt = time.Date(2026, 12, 30, 15, 31, 0, 0, time.UTC)

const (
	portalURL   = "https://pub-sandag.escribemeetings.com/"
	calendarURL = portalURL + "MeetingsCalendarView.aspx/GetCalendarMeetings"
	documentURL = portalURL + "FileStream.ashx?DocumentId="
)

func meetingPage(id string) string {
	return portalURL + "Meeting.aspx?Id=" + id + "&lang=English"
}

func fixture(t testing.TB, name string) string {
	t.Helper()
	body, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func checkWindow(now time.Time) sources.Window {
	return sources.Window{From: now.AddDate(0, 0, -30), To: now.AddDate(0, 0, 90)}
}

func check(t *testing.T, body string, now time.Time) ([]sources.Meeting, string, error) {
	t.Helper()
	var logs bytes.Buffer
	a, err := escribe.New(escribe.SANDAG, sources.Deps{
		Fetcher: fetchtest.Returning(body),
		Clock:   sourcestest.NewClock(now),
		Logger:  slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Meetings(t.Context(), checkWindow(now))
	if err == nil {
		err = sources.Validate(got)
	}
	return got, logs.String(), err
}

func assertMeetings(t *testing.T, got, want []sources.Meeting) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d meetings, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("meeting %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestSANDAGBoardMeetingsWithoutCommitteesFromTheRecordedCalendar(t *testing.T) {
	got, logs, err := check(t, fixture(t, "sandag_calendar.json"), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	upcoming := func(id string, startsAt time.Time) sources.Meeting {
		return sources.Meeting{SourceID: id, Title: "Board of Directors", StartsAt: startsAt, Status: sources.StatusScheduled, PageURL: portalURL}
	}
	assertMeetings(t, got, []sources.Meeting{
		{
			SourceID:     "8decf190-3e21-42d9-a7a9-bd932ff29547",
			Title:        "Board of Directors",
			StartsAt:     time.Date(2026, 12, 11, 17, 0, 0, 0, time.UTC),
			Status:       sources.StatusHeld,
			PageURL:      meetingPage("8decf190-3e21-42d9-a7a9-bd932ff29547"),
			AgendaURL:    documentURL + "19983",
			RecordingURL: "https://www.youtube.com/watch?v=Tivoca2b4lk",
		},
		upcoming("ce017920-f54e-4c0c-8aea-6843d555f3ca", time.Date(2027, 2, 12, 17, 0, 0, 0, time.UTC)),
		upcoming("1017b936-baf2-4f85-9538-78c7658fd7c0", time.Date(2027, 3, 12, 17, 0, 0, 0, time.UTC)),
		upcoming("b7ad1806-3cfc-4746-8dcb-c2b59fde3348", time.Date(2027, 3, 26, 16, 0, 0, 0, time.UTC)),
	})
	if logs != "" {
		t.Errorf("logs on the recorded calendar:\n%s", logs)
	}
}

func TestSANDAGCancelledBoardMeetingFromTheRecordedCalendar(t *testing.T) {
	got, _, err := check(t, fixture(t, "sandag_cancelled_board.json"), time.Date(2026, 6, 1, 13, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	assertMeetings(t, got, []sources.Meeting{
		{
			SourceID:     "a4ee2510-0000-488d-a267-46e858665fe9",
			Title:        "Board of Directors",
			StartsAt:     time.Date(2026, 5, 8, 16, 0, 0, 0, time.UTC),
			Status:       sources.StatusHeld,
			PageURL:      meetingPage("a4ee2510-0000-488d-a267-46e858665fe9"),
			AgendaURL:    documentURL + "14651",
			RecordingURL: "https://www.youtube.com/watch?v=EsCbiAKGjwo",
		},
		{
			SourceID: "689ec542-ec57-409b-95eb-25e397a952e3",
			Title:    "Board of Directors",
			StartsAt: time.Date(2026, 5, 22, 16, 0, 0, 0, time.UTC),
			Status:   sources.StatusCancelled,
			PageURL:  portalURL,
		},
	})
}

func TestCalendarIsAskedOnceForTheLocalDaysOfTheWindow(t *testing.T) {
	cases := map[string]struct {
		window sources.Window
		want   string
	}{
		"daily check": {
			checkWindow(recordedAt),
			`{"calendarEndDate":"2027-03-31","calendarStartDate":"2026-11-30"}`,
		},
		"already the next day in UTC": {
			sources.Window{From: time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC), To: time.Date(2027, 1, 1, 5, 0, 0, 0, time.UTC)},
			`{"calendarEndDate":"2027-01-01","calendarStartDate":"2026-11-30"}`,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fake := fetchtest.Returning(`{"d":[]}`)
			a, err := escribe.New(escribe.SANDAG, sources.Deps{Fetcher: fake, Clock: sourcestest.NewClock(recordedAt)})
			if err != nil {
				t.Fatal(err)
			}
			if got, err := a.Meetings(t.Context(), c.window); err != nil || len(got) != 0 {
				t.Fatalf("empty calendar: %+v, %v", got, err)
			}
			calls := fake.Calls()
			if len(calls) != 1 || calls[0].URL != calendarURL || strings.TrimSpace(string(calls[0].JSON)) != c.want {
				t.Errorf("requests = %+v, want one POST of %s to %s", calls, c.want, calendarURL)
			}
		})
	}
}
