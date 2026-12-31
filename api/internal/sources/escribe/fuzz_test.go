package escribe_test

import (
	"errors"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/escribe"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

func FuzzMeetings(f *testing.F) {
	f.Add(fixture(f, "sandag_calendar.json"))
	f.Add(fixture(f, "sandag_cancelled_board.json"))
	f.Add(`{"d":[{"ID":"a","MeetingName":"Board","MeetingType":"Board of Directors","StartDate":"2026/12/11 09:00:00","MeetingDocumentLink":[{"Type":"Agenda","Format":".pdf","Url":"//user@/a"},{"Type":"Video","Url":"https://x"}]}]}`)
	f.Fuzz(func(t *testing.T, body string) {
		a, err := escribe.New(escribe.SANDAG, sources.Deps{Fetcher: fetchtest.Returning(body), Clock: sourcestest.NewClock(recordedAt)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.Meetings(t.Context(), checkWindow(recordedAt))
		if err != nil {
			if !errors.Is(err, escribe.ErrMalformed) || sources.Retryable(err) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err := sources.Validate(got); err != nil {
			t.Fatal(err)
		}
	})
}
