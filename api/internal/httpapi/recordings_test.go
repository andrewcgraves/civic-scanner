package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage/storagetest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	audioKey       = "secret/bucket/key.mp3"
	audioLink      = "https://storage.test/secret/bucket/key.mp3?content-type=audio%2Fmpeg&expires=12h0m0s"
	audioMissing   = `{"code":"not_found","message":"recording audio not found"}` + "\n"
	recordingAudio = "/recordings/3d0a5c9e-6f0b-4c55-8a51-7c1f3f0e2b9d/audio"
)

var recordingID = uuid.MustParse("3d0a5c9e-6f0b-4c55-8a51-7c1f3f0e2b9d")

func storedAudio(t *testing.T) *storagetest.Fake {
	t.Helper()
	bucket := storagetest.New()
	if err := bucket.Put(t.Context(), audioKey, strings.NewReader("sound")); err != nil {
		t.Fatal(err)
	}
	return bucket
}

func audioStore() fakeStore {
	s := liveStore()
	s.audio = map[uuid.UUID]store.RecordingAudio{recordingID: {Key: audioKey, ExpiresAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}}
	return s
}

func getWithAudio(t *testing.T, s Store, path string, opts ...HandlerOption) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	rec := httptest.NewRecorder()
	spectest.Checked(t, NewRouter(NewHandler(s, logger, "test", opts...), logger)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec, logs.String()
}

func TestGetRecordingAudioRedirectsToATemporaryLink(t *testing.T) {
	rec, logs := getWithAudio(t, audioStore(), "/v1"+recordingAudio, WithAudio(storedAudio(t)))

	if rec.Code != http.StatusFound || rec.Header().Get("Location") != audioLink {
		t.Errorf("got %d to %q, want 302 to %q", rec.Code, rec.Header().Get("Location"), audioLink)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want none", rec.Body)
	}
	if strings.Contains(logs, "storage.test") || strings.Contains(logs, audioKey) {
		t.Errorf("logs expose the link: %s", logs)
	}
}

func TestGetRecordingAudioNotFound(t *testing.T) {
	wrapped := audioStore()
	wrapped.audioErr = fmt.Errorf("get live recording audio: %w", store.ErrNotFound)
	for _, tt := range []struct {
		name  string
		store fakeStore
		opts  []HandlerOption
	}{
		{"unknown, not live or no audio", liveStore(), []HandlerOption{WithAudio(storedAudio(t))}},
		{"wrapped not found", wrapped, []HandlerOption{WithAudio(storedAudio(t))}},
		{"storage not configured", audioStore(), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := getWithAudio(t, tt.store, "/v1"+recordingAudio, tt.opts...)
			assertError(t, rec, http.StatusNotFound, "not_found")
			if rec.Body.String() != audioMissing {
				t.Errorf("body = %q, want %q", rec.Body, audioMissing)
			}
		})
	}
}

func TestGetRecordingAudioRejectsMalformedID(t *testing.T) {
	rec, _ := getWithAudio(t, audioStore(), "/v1/recordings/not-a-uuid/audio", WithAudio(storedAudio(t)))
	assertError(t, rec, http.StatusBadRequest, "invalid_parameter")
}

func TestGetRecordingAudioInternalErrors(t *testing.T) {
	failing := audioStore()
	failing.audioErr = errors.New("boom")
	for _, tt := range []struct {
		name   string
		store  fakeStore
		bucket storage.Store
		log    string
	}{
		{"store", failing, storedAudio(t), "get recording audio failed"},
		{"storage", audioStore(), storagetest.Failing(errors.New("boom")), "link recording audio failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec, logs := getWithAudio(t, tt.store, "/v1"+recordingAudio, WithAudio(tt.bucket))
			assertError(t, rec, http.StatusInternalServerError, "internal_error")
			if rec.Header().Get("Location") != "" || strings.Contains(rec.Body.String(), "boom") {
				t.Errorf("Location %q, body %s; want neither a link nor the cause", rec.Header().Get("Location"), rec.Body)
			}
			if !strings.Contains(logs, tt.log) || !strings.Contains(logs, recordingID.String()) || !strings.Contains(logs, "boom") {
				t.Errorf("logs = %s, want %q with the recording and the cause", logs, tt.log)
			}
		})
	}
}

func TestGetMeetingAudioPath(t *testing.T) {
	deletedAt := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	withAudio := store.Recording{ID: recordingID, SourceURL: "https://example.com/1", Audio: &store.RecordingAudio{Key: audioKey, ExpiresAt: deletedAt}}
	withoutAudio := store.Recording{ID: recordingID, SourceURL: "https://example.com/1", AudioDeletedAt: &deletedAt}
	for _, tt := range []struct {
		name      string
		recording store.Recording
		opts      []HandlerOption
		want      bool
	}{
		{"stored audio", withAudio, []HandlerOption{WithAudio(storedAudio(t))}, true},
		{"no stored audio", withoutAudio, []HandlerOption{WithAudio(storedAudio(t))}, false},
		{"storage not configured", withAudio, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := meetingStore(store.MeetingDetail{Meeting: boardMeeting, Agency: laMetro, Recordings: []store.RecordingDetail{{Recording: tt.recording}}})
			rec, _ := getWithAudio(t, s, meetingPath, tt.opts...)
			body := rec.Body.String()
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", rec.Code, body)
			}
			if got := strings.Contains(body, `"audioPath":"`+recordingAudio+`"`); got != tt.want || strings.Contains(body, "audioPath") != tt.want {
				t.Errorf("body = %s, want audioPath: %v", body, tt.want)
			}
			if strings.Contains(body, audioKey) || strings.Contains(body, "storage.test") {
				t.Errorf("body exposes where the audio is stored: %s", body)
			}
		})
	}
}
