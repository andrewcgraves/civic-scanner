package storage_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage"
)

func TestUnconfiguredStoreReturnsNotConfigured(t *testing.T) {
	store, err := storage.New(config.Storage{})
	if err != nil {
		t.Fatalf("New with no settings: %v", err)
	}
	ctx := t.Context()

	calls := map[string]func() error{
		"Put":           func() error { return store.Put(ctx, "k", strings.NewReader("x")) },
		"Get":           func() error { _, err := store.Get(ctx, "k"); return err },
		"Delete":        func() error { return store.Delete(ctx, "k") },
		"Stat":          func() error { _, err := store.Stat(ctx, "k"); return err },
		"ListOlderThan": func() error { _, err := store.ListOlderThan(ctx, time.Now()); return err },
		"ListPrefix":    func() error { _, err := store.ListPrefix(ctx, "p/"); return err },
		"PresignGet": func() error {
			_, err := store.PresignGet(ctx, "k", storage.LinkOptions{Expires: time.Hour})
			return err
		},
	}
	for name, call := range calls {
		err := call()
		if !errors.Is(err, storage.ErrNotConfigured) {
			t.Errorf("%s error = %v, want ErrNotConfigured", name, err)
		}
		if storage.IsRetryable(err) {
			t.Errorf("%s error is retryable, want permanent", name)
		}
	}
}

func TestNewRejectsPartialConfig(t *testing.T) {
	_, err := storage.New(config.Storage{Endpoint: "http://localhost:9000", Region: "auto"})
	if err == nil {
		t.Fatal("New with only an endpoint succeeded, want error")
	}
}

func serverReplying(t *testing.T, status int) config.Storage {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return config.Storage{
		Endpoint:        srv.URL,
		Region:          "auto",
		Bucket:          "audio",
		AccessKeyID:     "key",
		SecretAccessKey: config.NewSecret("secret"),
		PathStyle:       true,
	}
}

func TestErrorsAreClassified(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		notFound  bool
		retryable bool
	}{
		{"missing object", http.StatusNotFound, true, false},
		{"forbidden", http.StatusForbidden, false, false},
		{"bad request", http.StatusBadRequest, false, false},
		{"throttled", http.StatusTooManyRequests, false, true},
		{"request timeout", http.StatusRequestTimeout, false, true},
		{"server error", http.StatusInternalServerError, false, true},
		{"unavailable", http.StatusServiceUnavailable, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, err := storage.New(serverReplying(t, tc.status))
			if err != nil {
				t.Fatalf("New: %v", err)
			}

			_, statErr := store.Stat(t.Context(), "k")
			_, getErr := store.Get(t.Context(), "k")
			putErr := store.Put(t.Context(), "k", strings.NewReader("x"))

			for name, err := range map[string]error{"Stat": statErr, "Get": getErr, "Put": putErr} {
				if err == nil {
					t.Fatalf("%s succeeded, want error", name)
				}
				if got := errors.Is(err, storage.ErrNotFound); name != "Put" && got != tc.notFound {
					t.Errorf("%s ErrNotFound = %v, want %v (err %v)", name, got, tc.notFound, err)
				}
				if got := storage.IsRetryable(err); got != tc.retryable {
					t.Errorf("%s retryable = %v, want %v (err %v)", name, got, tc.retryable, err)
				}
			}
		})
	}
}

func TestUnreachableEndpointIsRetryable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	cfg := config.Storage{Endpoint: srv.URL, Region: "auto", Bucket: "audio", AccessKeyID: "k", SecretAccessKey: config.NewSecret("s"), PathStyle: true}
	srv.Close()
	store, err := storage.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = store.Stat(t.Context(), "k")

	if !storage.IsRetryable(err) {
		t.Errorf("err = %v, want retryable", err)
	}
}

func TestPresignGetSignsLocally(t *testing.T) {
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")

	for _, tc := range []struct {
		name      string
		endpoint  string
		pathStyle bool
		link      storage.LinkOptions
		wantURL   string
		wantQuery map[string]string
	}{
		{
			"path style with a content type", srv.URL, true,
			storage.LinkOptions{Expires: 12 * time.Hour, ContentType: "audio/mpeg"},
			"http://" + host + "/audio/recordings/1.mp3",
			map[string]string{"X-Amz-Expires": "43200", "response-content-type": "audio/mpeg"},
		},
		{
			"virtual hosted style without a content type", "https://storage.invalid", false,
			storage.LinkOptions{Expires: time.Minute},
			"https://audio.storage.invalid/recordings/1.mp3",
			map[string]string{"X-Amz-Expires": "60", "response-content-type": ""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := storage.New(config.Storage{
				Endpoint: tc.endpoint, Region: "auto", Bucket: "audio", AccessKeyID: "key", SecretAccessKey: config.NewSecret("hidden"), PathStyle: tc.pathStyle,
			})
			if err != nil {
				t.Fatalf("New: %v", err)
			}

			link, err := store.PresignGet(t.Context(), "recordings/1.mp3", tc.link)
			if err != nil {
				t.Fatalf("PresignGet: %v", err)
			}

			got, err := url.Parse(link)
			if err != nil {
				t.Fatalf("parse link: %v", err)
			}
			query := got.Query()
			got.RawQuery = ""
			if got.String() != tc.wantURL {
				t.Errorf("link = %s, want %s", got, tc.wantURL)
			}
			for name, want := range tc.wantQuery {
				if query.Get(name) != want || query.Has(name) != (want != "") {
					t.Errorf("%s = %q, want %q", name, query[name], want)
				}
			}
			if query.Get("X-Amz-Signature") == "" || !strings.HasPrefix(query.Get("X-Amz-Credential"), "key/") {
				t.Errorf("query = %v, want it signed with the access key", query)
			}
			if strings.Contains(link, "hidden") {
				t.Error("link contains the secret key")
			}
		})
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("signing made %d requests, want none", n)
	}
}

func TestPresignGetRequiresAnExpiry(t *testing.T) {
	store, err := storage.New(config.Storage{Endpoint: "https://storage.invalid", Region: "auto", Bucket: "audio", AccessKeyID: "k", SecretAccessKey: config.NewSecret("s")})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	link, err := store.PresignGet(t.Context(), "k", storage.LinkOptions{})

	if err == nil || storage.IsRetryable(err) || link != "" {
		t.Errorf("PresignGet = %q, %v; want no link and a permanent error", link, err)
	}
}
