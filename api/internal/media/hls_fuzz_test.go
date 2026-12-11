package media

import (
	"errors"
	"math"
	"net/url"
	"os"
	"slices"
	"testing"
)

func FuzzParsePlaylist(f *testing.F) {
	seed, err := os.ReadFile("testdata/castus_rctc_out.m3u8")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Add([]byte(wowzaMaster))
	f.Add([]byte(mediaPlaylist(3, "#EXT-X-MAP:URI=\"init.mp4\"\n#EXT-X-KEY:METHOD=NONE\n#EXT-X-DISCONTINUITY\n")))
	f.Add([]byte("#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,URI=\"audio.m3u8\"\n#EXT-X-I-FRAME-STREAM-INF:URI=\"iframe.m3u8\"\n"))
	f.Add([]byte("#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\n#EXTINF:1,\na.ts\n"))
	f.Add([]byte("#EXTM3U\n#EXTINF:1,\nhttps://evil.test/a.ts\n"))
	base, err := url.Parse(hlsBase + "playlist.m3u8")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		p, err := parsePlaylist(body, base, DefaultHosts.Media, Guard{})
		if err != nil {
			if !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrUnsupported) && !errors.Is(err, ErrLimitExceeded) && !errors.Is(err, ErrForbiddenHost) {
				t.Fatalf("unclassified error: %v", err)
			}
			return
		}
		if p.master && p.segments > 0 {
			t.Fatal("accepted a playlist that is both master and media")
		}
		if len(p.refs) > maxPlaylistEntries {
			t.Fatalf("%d refs, at most %d", len(p.refs), maxPlaylistEntries)
		}
		if p.duration < 0 || math.IsNaN(p.duration) || math.IsInf(p.duration, 0) {
			t.Fatalf("duration %v", p.duration)
		}
		for _, ref := range p.refs {
			u, err := url.Parse(ref)
			if err != nil {
				t.Fatalf("ref %q does not parse: %v", ref, err)
			}
			if err := (Guard{}).checkURL(u, DefaultHosts.Media); err != nil {
				t.Fatalf("ref %q is not an allowed host: %v", ref, err)
			}
		}
		listed := 0
		seen := map[string]bool{}
		for _, run := range p.runs {
			if len(run) == 0 {
				t.Fatal("empty run")
			}
			for _, u := range run {
				if !slices.Contains(p.refs, u) {
					t.Fatalf("run entry %q is not a ref", u)
				}
				if !seen[u] {
					listed++
				}
				seen[u] = true
			}
		}
		if listed < p.segments {
			t.Fatalf("%d segments, but runs list %d distinct entries", p.segments, listed)
		}
		for _, v := range p.variants {
			if !slices.Contains(p.refs, v.url) {
				t.Fatalf("variant %q is not a ref", v.url)
			}
		}
		for _, a := range p.audio {
			if !slices.Contains(p.refs, a) {
				t.Fatalf("audio %q is not a ref", a)
			}
		}
	})
}
