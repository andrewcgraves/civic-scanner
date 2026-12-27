package legistar_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/legistar"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

func seed(f *testing.F, name string) []byte {
	f.Helper()
	body, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		f.Fatal(err)
	}
	return body
}

func FuzzMeetings(f *testing.F) {
	for _, name := range []string{"metro_board_events.json", "metro_events_with_committee.json", "octa_board_events.json", "octa_board_history.json", "octa_events_with_committees.json", "metro_board_events.xml", "octa_board_events.xml"} {
		f.Add(seed(f, name))
	}
	f.Add([]byte(`[{"EventId":"one"}]`))
	f.Add([]byte(`{"Message":"An error has occurred."}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		a, err := legistar.New(legistar.LAMetro, sources.Deps{Fetcher: serving(body), Clock: sourcestest.NewClock(recordedAt)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.Meetings(t.Context(), checkWindow(recordedAt))
		if err != nil {
			if !errors.Is(err, legistar.ErrMalformed) || sources.Retryable(err) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err := sources.Validate(got); err != nil {
			t.Fatal(err)
		}
	})
}
