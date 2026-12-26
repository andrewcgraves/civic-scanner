package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
)

const testVisitorSecret = "0123456789abcdef0123456789abcdef"

type limitedRouter struct {
	t      *testing.T
	now    *time.Time
	router http.Handler
}

func newLimitedRouter(t *testing.T) *limitedRouter {
	t.Helper()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.DiscardHandler)
	h := NewHandler(fakeStore{}, logger, "test", WithClock(clock.Func(func() time.Time { return now })), WithVisitorAddressSecret(testVisitorSecret))
	return &limitedRouter{t: t, now: &now, router: spectest.Checked(t, NewRouter(h, logger))}
}

func (l *limitedRouter) serve(method, path, address string) *httptest.ResponseRecorder {
	l.t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("X-Real-IP", address)
	rec := httptest.NewRecorder()
	l.router.ServeHTTP(rec, req)
	return rec
}

func (l *limitedRouter) exhaust(method, path, address string, allowed int) {
	l.t.Helper()
	for i := range allowed {
		if rec := l.serve(method, path, address); rec.Code == http.StatusTooManyRequests {
			l.t.Fatalf("%s %s request %d from %s was limited, want %d allowed", method, path, i+1, address, allowed)
		}
	}
}

func assertLimited(t *testing.T, rec *httptest.ResponseRecorder, retryAfter int) {
	t.Helper()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != strconv.Itoa(retryAfter) {
		t.Errorf("Retry-After = %q, want %d", got, retryAfter)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var body v1.Error
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != "rate_limited" {
		t.Errorf("body = %q (%v), want a rate_limited Error", rec.Body.String(), err)
	}
}

func TestRateLimitPerClientAddress(t *testing.T) {
	l := newLimitedRouter(t)
	l.exhaust(http.MethodGet, "/v1/agencies", "203.0.113.1", generalRate.burst)

	assertLimited(t, l.serve(http.MethodGet, "/v1/meetings/0b6a1f8e-4c5d-4e7f-8a9b-0c1d2e3f4a5b", "203.0.113.1"), 1)
	if rec := l.serve(http.MethodGet, "/v1/agencies", "203.0.113.2"); rec.Code != http.StatusOK {
		t.Errorf("another address got %d, want 200", rec.Code)
	}

	*l.now = l.now.Add(generalRate.every)
	if rec := l.serve(http.MethodGet, "/v1/agencies", "203.0.113.1"); rec.Code != http.StatusOK {
		t.Errorf("after the refill got %d, want 200", rec.Code)
	}
	assertLimited(t, l.serve(http.MethodGet, "/v1/agencies", "203.0.113.1"), 1)
}

func TestRateLimitTighterRoutes(t *testing.T) {
	for _, tt := range []struct {
		path   string
		policy ratePolicy
	}{
		{"/v1/agency-submissions", submissionRate},
		{"/v1/billing/checkout-session", checkoutRate},
		{"/v1/webhook-subscriptions/0b6a1f8e-4c5d-4e7f-8a9b-0c1d2e3f4a5b/test", webhookTestRate},
	} {
		t.Run(tt.path, func(t *testing.T) {
			l := newLimitedRouter(t)
			l.exhaust(http.MethodPost, tt.path, "203.0.113.1", tt.policy.burst)

			assertLimited(t, l.serve(http.MethodPost, tt.path, "203.0.113.1"), int(tt.policy.every.Seconds()))
			if rec := l.serve(http.MethodPost, tt.path, "203.0.113.2"); rec.Code == http.StatusTooManyRequests {
				t.Errorf("another address was limited")
			}
			if rec := l.serve(http.MethodGet, "/v1/agencies", "203.0.113.1"); rec.Code != http.StatusOK {
				t.Errorf("an ordinary route from the same address got %d, want 200", rec.Code)
			}
		})
	}
}

func TestRateLimitRefusalTakesNoGeneralAllowance(t *testing.T) {
	l := newLimitedRouter(t)
	l.exhaust(http.MethodPost, "/v1/agency-submissions", "203.0.113.1", submissionRate.burst)
	for range 10 {
		assertLimited(t, l.serve(http.MethodPost, "/v1/agency-submissions", "203.0.113.1"), int(submissionRate.every.Seconds()))
	}
	l.exhaust(http.MethodGet, "/v1/agencies", "203.0.113.1", generalRate.burst-submissionRate.burst)
	assertLimited(t, l.serve(http.MethodGet, "/v1/agencies", "203.0.113.1"), 1)
}

func TestRateLimitSkipsHealthAndStripe(t *testing.T) {
	l := newLimitedRouter(t)
	for range generalRate.burst + 10 {
		if rec := l.serve(http.MethodGet, "/v1/healthz", "203.0.113.1"); rec.Code == http.StatusTooManyRequests {
			t.Fatal("the health check was limited")
		}
		if rec := l.serve(http.MethodPost, "/v1/billing/stripe-webhook", "203.0.113.1"); rec.Code == http.StatusTooManyRequests {
			t.Fatal("the Stripe webhook was limited")
		}
	}
}

func TestRateLimitForgetsIdleClients(t *testing.T) {
	limits := newRateLimiter()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	limits.take(now, "203.0.113.1", []ratePolicy{generalRate, submissionRate})
	limits.take(now.Add(generalRate.idleTTL()), "203.0.113.2", []ratePolicy{generalRate})
	if _, ok := limits.buckets[bucketKey{policy: generalRate.name, client: "203.0.113.1"}]; ok {
		t.Error("an idle general bucket was kept")
	}
	if _, ok := limits.buckets[bucketKey{policy: submissionRate.name, client: "203.0.113.1"}]; !ok {
		t.Error("a submission bucket that has not refilled was dropped")
	}
	limits.take(now.Add(submissionRate.idleTTL()), "203.0.113.2", []ratePolicy{generalRate})
	if len(limits.buckets) != 1 {
		t.Errorf("buckets = %v, want only the active client's", limits.buckets)
	}
}

func TestClientAddress(t *testing.T) {
	for _, tt := range []struct {
		name    string
		remote  string
		headers map[string]string
		secret  string
		want    string
	}{
		{"the proxy's client address", "10.0.0.1:443", map[string]string{"X-Real-IP": "203.0.113.7"}, "", "203.0.113.7"},
		{"the connection without a proxy header", "198.51.100.4:5555", nil, "", "198.51.100.4"},
		{"the connection when the proxy header is not an address", "198.51.100.4:5555", map[string]string{"X-Real-IP": "nonsense"}, "", "198.51.100.4"},
		{"the visitor with the shared secret", "10.0.0.1:443", map[string]string{"X-Real-IP": "203.0.113.7", "X-Visitor-Address": "192.0.2.50", "X-Visitor-Secret": testVisitorSecret}, testVisitorSecret, "192.0.2.50"},
		{"not the visitor with a wrong secret", "10.0.0.1:443", map[string]string{"X-Real-IP": "203.0.113.7", "X-Visitor-Address": "192.0.2.50", "X-Visitor-Secret": "guess"}, testVisitorSecret, "203.0.113.7"},
		{"not the visitor when no secret is configured", "10.0.0.1:443", map[string]string{"X-Real-IP": "203.0.113.7", "X-Visitor-Address": "192.0.2.50", "X-Visitor-Secret": ""}, "", "203.0.113.7"},
		{"not a visitor value that is not an address", "10.0.0.1:443", map[string]string{"X-Real-IP": "203.0.113.7", "X-Visitor-Address": "192.0.2.50, 192.0.2.51", "X-Visitor-Secret": testVisitorSecret}, testVisitorSecret, "203.0.113.7"},
		{"an IPv6 client by its /64", "10.0.0.1:443", map[string]string{"X-Real-IP": "2001:db8:1:2:aaaa::1"}, "", "2001:db8:1:2::/64"},
		{"an IPv4-mapped address as IPv4", "10.0.0.1:443", map[string]string{"X-Real-IP": "::ffff:203.0.113.7"}, "", "203.0.113.7"},
		{"unknown without any address", "pipe", nil, "", "unknown"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/agencies", nil)
			req.RemoteAddr = tt.remote
			for name, value := range tt.headers {
				req.Header.Set(name, value)
			}
			if got := clientAddress(req, tt.secret); got != tt.want {
				t.Errorf("clientAddress = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRatePoliciesFor(t *testing.T) {
	for _, tt := range []struct {
		method, path string
		want         []string
	}{
		{http.MethodGet, "/v1/healthz", nil},
		{http.MethodPost, "/v1/billing/stripe-webhook", nil},
		{http.MethodGet, "/v1/agency-submissions", []string{"general"}},
		{http.MethodPost, "/v1/agency-submissions", []string{"general", "agency-submission"}},
		{http.MethodPost, "/v1/billing/checkout-session", []string{"general", "checkout-session"}},
		{http.MethodPost, "/v1/webhook-subscriptions/abc/test", []string{"general", "webhook-test"}},
		{http.MethodPost, "/v1/webhook-subscriptions//test", []string{"general"}},
		{http.MethodPost, "/v1/webhook-subscriptions/a/b/test", []string{"general"}},
		{http.MethodPost, "/v1/webhook-subscriptions", []string{"general"}},
	} {
		var got []string
		for _, p := range ratePoliciesFor(tt.method, tt.path) {
			got = append(got, p.name)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s %s policies = %v, want %v", tt.method, tt.path, got, tt.want)
		}
	}
}
