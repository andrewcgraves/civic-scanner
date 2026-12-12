package vctc_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/vctc"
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
	videos := seed(f, "vctc_youtube_feed.xml")
	for _, name := range []string{"vctc_commission_meetings.json", "vctc_history.json", "vctc_mixed_types_upcoming.json", "vctc_special_meetings.json"} {
		f.Add(seed(f, name), videos)
	}
	f.Add([]byte(`[1, "x", {"id": "24950"}]`), []byte(`<rss><channel></channel></rss>`))
	f.Fuzz(func(t *testing.T, posts, videos []byte) {
		a, err := vctc.New(withYouTube(), sources.Deps{Fetcher: serving(posts, videos), Clock: sourcestest.NewClock(recordedAt)})
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.Meetings(t.Context(), checkWindow(recordedAt))
		if err != nil {
			if !errors.Is(err, vctc.ErrMalformed) || sources.Retryable(err) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err := sources.Validate(got); err != nil {
			t.Fatal(err)
		}
	})
}
