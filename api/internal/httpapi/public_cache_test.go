package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

var strongETag = regexp.MustCompile(`^"[0-9a-f]{32}"$`)

func getWithIfNoneMatch(t *testing.T, s Store, path, ifNoneMatch string) *httptest.ResponseRecorder {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	spectest.Checked(t, NewRouter(NewHandler(s, logger, "test"), logger)).ServeHTTP(rec, req)
	return rec
}

func publicListStore() fakeStore {
	s := liveStore()
	s.agencies = []store.Agency{laMetro}
	s.page = store.MeetingPage{Meetings: []store.Meeting{{
		ID: uuid.MustParse("0b6c1f0e-8a8d-4b1e-9b8f-1f2a3b4c5d6e"), AgencyID: laMetro.ID, Title: "Board of Directors",
		StartsAt: time.Date(2026, 3, 26, 17, 0, 0, 0, time.UTC), Status: "scheduled", SourceID: "1",
	}}}
	return s
}

var publicListPaths = []string{
	"/v1/agencies",
	"/v1/agencies/la-metro",
	"/v1/agencies/la-metro/meetings",
	"/v1/agencies/la-metro/meetings?limit=1",
}

func TestPublicListsSendCacheControlAndETag(t *testing.T) {
	for _, path := range publicListPaths {
		t.Run(path, func(t *testing.T) {
			first := getWithIfNoneMatch(t, publicListStore(), path, "")
			again := getWithIfNoneMatch(t, publicListStore(), path, "")

			if first.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", first.Code, first.Body.String())
			}
			if got := first.Header().Get("Cache-Control"); got != "public, max-age=300" {
				t.Errorf("Cache-Control = %q", got)
			}
			etag := first.Header().Get("ETag")
			if !strongETag.MatchString(etag) {
				t.Errorf("ETag = %q, want a strong hex validator", etag)
			}
			if again.Header().Get("ETag") != etag {
				t.Errorf("ETag changed between identical responses: %q, %q", etag, again.Header().Get("ETag"))
			}
		})
	}
}

func TestPublicListsAnswerAMatchingIfNoneMatchWith304(t *testing.T) {
	for _, path := range publicListPaths {
		t.Run(path, func(t *testing.T) {
			etag := getWithIfNoneMatch(t, publicListStore(), path, "").Header().Get("ETag")

			for _, header := range []string{etag, "W/" + etag, `"stale", ` + etag, "*"} {
				rec := getWithIfNoneMatch(t, publicListStore(), path, header)
				if rec.Code != http.StatusNotModified {
					t.Fatalf("If-None-Match %s: status = %d", header, rec.Code)
				}
				if rec.Body.Len() != 0 {
					t.Errorf("If-None-Match %s: body = %q, want none", header, rec.Body.String())
				}
				if rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != "public, max-age=300" {
					t.Errorf("If-None-Match %s: headers = %v", header, rec.Header())
				}
			}
		})
	}
}

func TestPublicListsAnswerAStaleIfNoneMatchWithTheNewBody(t *testing.T) {
	for _, path := range publicListPaths {
		t.Run(path, func(t *testing.T) {
			before := getWithIfNoneMatch(t, publicListStore(), path, "").Header().Get("ETag")
			changed := publicListStore()
			renamed := laMetro
			renamed.Name = "Los Angeles Metro"
			changed.agencies = []store.Agency{renamed}
			changed.live = map[string]store.Agency{renamed.Slug: renamed}
			changed.page.Meetings[0].Title = "Board of Directors (rescheduled)"

			rec := getWithIfNoneMatch(t, changed, path, before)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if after := rec.Header().Get("ETag"); after == before || !strongETag.MatchString(after) {
				t.Errorf("ETag = %q after a change, was %q", after, before)
			}
		})
	}
}
