package fetch_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
)

type visit struct {
	start, end time.Time
}

type visitLog struct {
	mu      sync.Mutex
	active  int
	overlap bool
	visits  []visit
}

func (l *visitLog) enter() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.active++
	if l.active > 1 {
		l.overlap = true
	}
	return time.Now()
}

func (l *visitLog) leave(start time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.active--
	l.visits = append(l.visits, visit{start: start, end: time.Now()})
}

func fetchAll(t *testing.T, f fetch.Fetcher, reqs ...fetch.Request) []error {
	t.Helper()
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup
	for i, req := range reqs {
		wg.Go(func() {
			_, errs[i] = f.Fetch(t.Context(), req)
		})
	}
	wg.Wait()
	return errs
}

func TestPlainFetchesOneHostOneRequestAtATime(t *testing.T) {
	log := &visitLog{}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		start := log.enter()
		time.Sleep(50 * time.Millisecond)
		log.leave(start)
	}))
	defer srv.Close()

	for i, err := range fetchAll(t, localPlain(plainConfig()), fetch.Request{URL: srv.URL + "/a"}, fetch.Request{URL: srv.URL + "/b"}, fetch.Request{URL: srv.URL + "/c", JSON: []byte(`{}`)}) {
		if err != nil {
			t.Fatalf("fetch %d: %v", i, err)
		}
	}

	if log.overlap {
		t.Fatal("two requests to the same host ran at once")
	}
	if len(log.visits) != 3 {
		t.Fatalf("visits = %d, want 3", len(log.visits))
	}
	for i := 1; i < len(log.visits); i++ {
		if gap := log.visits[i].start.Sub(log.visits[i-1].end); gap < fetch.SameHostDelay {
			t.Errorf("gap before request %d = %s, want at least %s", i, gap, fetch.SameHostDelay)
		}
	}
}

func TestPlainFetchesDifferentHostsInParallel(t *testing.T) {
	var arrived atomic.Int32
	both := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()

	other := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	for i, err := range fetchAll(t, localPlain(plainConfig()), fetch.Request{URL: srv.URL}, fetch.Request{URL: other}) {
		if err != nil {
			t.Errorf("fetch %d: %v", i, err)
		}
	}
}

func TestPlainStopsWaitingForItsHostWhenTheContextEnds(t *testing.T) {
	var requests atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
		<-release
	}))
	defer srv.Close()

	f := localPlain(plainConfig())
	first := make(chan error, 1)
	go func() {
		_, err := f.Fetch(t.Context(), fetch.Request{URL: srv.URL + "/slow"})
		first <- err
	}()
	for requests.Load() == 0 {
		time.Sleep(time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := f.Fetch(ctx, fetch.Request{URL: srv.URL + "/queued"})
	if !errors.Is(err, context.DeadlineExceeded) || !fetch.IsRetryable(err) {
		t.Errorf("err = %v, want a retryable deadline error", err)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}

	close(release)
	if err := <-first; err != nil {
		t.Errorf("first fetch: %v", err)
	}
}
