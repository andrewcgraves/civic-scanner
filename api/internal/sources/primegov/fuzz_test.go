package primegov_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/primegov"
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
	f.Add(seed(f, "sbcta_upcoming.json"), seed(f, "sbcta_archived_2026.json"))
	f.Add(seed(f, "sbcta_archived_2026.json"), []byte("[]"))
	f.Add([]byte(`[1, "x", {"id": "100"}]`), []byte("null"))
	f.Fuzz(func(t *testing.T, upcoming, archived []byte) {
		a, err := primegov.New(primegov.SBCTA, sources.Deps{Fetcher: serving(upcoming, map[int][]byte{recordedAt.Year(): archived}), Clock: sourcestest.NewClock(recordedAt)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.Meetings(t.Context(), checkWindow(recordedAt))
		if err != nil {
			if !errors.Is(err, primegov.ErrMalformed) || sources.Retryable(err) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err := sources.Validate(got); err != nil {
			t.Fatal(err)
		}
	})
}
