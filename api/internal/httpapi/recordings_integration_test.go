//go:build integration

package httpapi_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi"
	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage/storagetest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func TestRecordingAudioAgainstPostgres(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	bucket := storagetest.New()
	logger := slog.New(slog.DiscardHandler)
	srv := httptest.NewServer(spectest.Checked(t, httpapi.NewRouter(httpapi.NewHandler(s, logger, "test", httpapi.WithAudio(bucket)), logger)))
	t.Cleanup(srv.Close)

	seedAudio := func(slug, status string) (uuid.UUID, store.Recording) {
		t.Helper()
		meetingID := seedMeeting(t, pool, seedAgency(t, pool, slug, status), slug, time.Date(2026, 3, 1, 18, 0, 0, 0, time.UTC))
		cleanupMeetingChildren(t, pool, meetingID)
		rec, _, err := s.UpsertRecording(ctx, store.RecordingInput{MeetingID: meetingID, SourceURL: "https://example.com/video/" + slug})
		if err != nil {
			t.Fatal(err)
		}
		key := "recordings/" + rec.ID.String() + ".mp3"
		if err := bucket.Put(ctx, key, strings.NewReader("sound")); err != nil {
			t.Fatal(err)
		}
		if rec, err = s.SetRecordingAudio(ctx, rec.ID, store.RecordingAudio{Key: key, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		return meetingID, rec
	}
	liveMeeting, live := seedAudio("it-recording-audio", "live")
	_, pending := seedAudio("it-recording-audio-pending", "pending")

	var detail v1.MeetingDetail
	getJSON(t, srv.URL+"/v1/meetings/"+liveMeeting.String(), http.StatusOK, &detail)
	if len(detail.Recordings) != 1 || detail.Recordings[0].AudioPath == nil {
		t.Fatalf("recordings = %+v, want one with an audioPath", detail.Recordings)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/v1" + *detail.Recordings[0].AudioPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if location := resp.Header.Get("Location"); resp.StatusCode != http.StatusFound || !strings.HasPrefix(location, "https://storage.test/"+live.Audio.Key+"?") {
		t.Errorf("audio = %d to %q, want 302 to %s", resp.StatusCode, location, live.Audio.Key)
	}

	_, unknown := getBody(t, srv.URL+"/v1/recordings/"+uuid.NewString()+"/audio")
	code, notLive := getBody(t, srv.URL+"/v1/recordings/"+pending.ID.String()+"/audio")
	if code != http.StatusNotFound || notLive != unknown || !strings.Contains(unknown, `"code":"not_found"`) {
		t.Errorf("pending agency's audio = %d %q, unknown = %q; want the same 404", code, notLive, unknown)
	}
}
