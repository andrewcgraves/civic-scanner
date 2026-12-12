package granicus_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/granicus"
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
	f.Add(seed(f, "metrolink_agendas.xml"), seed(f, "metrolink_vod.xml"))
	f.Add(seed(f, "sacramento_agendas_upcoming.xml"), rss())
	f.Add(rss(), seed(f, "metrolink_vod.xml"))
	f.Add([]byte(`<rss version="2.0"></rss>`), rss())
	f.Fuzz(func(t *testing.T, agendas, vod []byte) {
		a, err := granicus.New(granicus.Metrolink, sources.Deps{Fetcher: serving(agendas, vod), Clock: sourcestest.NewClock(recordedAt)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.Meetings(t.Context(), checkWindow(recordedAt))
		if err != nil {
			if !errors.Is(err, granicus.ErrMalformed) || sources.Retryable(err) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err := sources.Validate(got); err != nil {
			t.Fatal(err)
		}
	})
}
