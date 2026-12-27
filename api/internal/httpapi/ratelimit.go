package httpapi

import (
	"crypto/subtle"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	healthPath             = "/v1/healthz"
	agencySubmissionsPath  = "/v1/agency-submissions"
	checkoutSessionPath    = "/v1/billing/checkout-session"
	webhookTestSuffix      = "/test"
	proxyClientHeader      = "X-Real-IP"
	visitorAddressHeader   = "X-Visitor-Address"
	visitorSecretHeader    = "X-Visitor-Secret"
	rateLimitSweepInterval = time.Minute
	ipv6ClientPrefixBits   = 64
)

type ratePolicy struct {
	name  string
	every time.Duration
	burst int
}

func (p ratePolicy) idleTTL() time.Duration { return p.every * time.Duration(p.burst) }

var (
	generalRate     = ratePolicy{name: "general", every: 500 * time.Millisecond, burst: 120}
	submissionRate  = ratePolicy{name: "agency-submission", every: 12 * time.Minute, burst: 5}
	checkoutRate    = ratePolicy{name: "checkout-session", every: time.Minute, burst: 5}
	webhookTestRate = ratePolicy{name: "webhook-test", every: 12 * time.Second, burst: 5}
)

func WithVisitorAddressSecret(secret string) HandlerOption {
	return func(h *Handler) { h.visitorSecret = secret }
}

type bucketKey struct {
	policy string
	client string
}

type bucket struct {
	limiter *rate.Limiter
	ttl     time.Duration
	seen    time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	buckets   map[bucketKey]*bucket
	lastSweep time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: map[bucketKey]*bucket{}}
}

func (l *rateLimiter) take(now time.Time, client string, policies []ratePolicy) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	reservations := make([]*rate.Reservation, 0, len(policies))
	var wait time.Duration
	for _, p := range policies {
		r := l.bucket(now, p, client).limiter.ReserveN(now, 1)
		reservations = append(reservations, r)
		wait = max(wait, r.DelayFrom(now))
	}
	if wait > 0 {
		for _, r := range reservations {
			r.CancelAt(now)
		}
	}
	return wait
}

func (l *rateLimiter) bucket(now time.Time, p ratePolicy, client string) *bucket {
	key := bucketKey{policy: p.name, client: client}
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{limiter: rate.NewLimiter(rate.Every(p.every), p.burst), ttl: p.idleTTL()}
		l.buckets[key] = b
	}
	b.seen = now
	return b
}

func (l *rateLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < rateLimitSweepInterval {
		return
	}
	l.lastSweep = now
	for key, b := range l.buckets {
		if now.Sub(b.seen) >= b.ttl {
			delete(l.buckets, key)
		}
	}
}

func (h *Handler) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		policies := ratePoliciesFor(r.Method, r.URL.Path)
		if len(policies) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		wait := h.limits.take(h.clock.Now(), clientAddress(r, h.visitorSecret), policies)
		if wait <= 0 {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests from this address; retry after the time in Retry-After")
	})
}

func ratePoliciesFor(method, path string) []ratePolicy {
	switch {
	case path == healthPath || path == stripeWebhookPath:
		return nil
	case method != http.MethodPost:
		return []ratePolicy{generalRate}
	case path == agencySubmissionsPath:
		return []ratePolicy{generalRate, submissionRate}
	case path == checkoutSessionPath:
		return []ratePolicy{generalRate, checkoutRate}
	case isWebhookTestPath(path):
		return []ratePolicy{generalRate, webhookTestRate}
	}
	return []ratePolicy{generalRate}
}

func isWebhookTestPath(path string) bool {
	id, ok := strings.CutPrefix(path, webhookSubscriptionsPattern+"/")
	if !ok {
		return false
	}
	id, ok = strings.CutSuffix(id, webhookTestSuffix)
	return ok && id != "" && !strings.Contains(id, "/")
}

func clientAddress(r *http.Request, visitorSecret string) string {
	if visitorSecret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(visitorSecretHeader)), []byte(visitorSecret)) == 1 {
		if addr, ok := parseAddress(r.Header.Get(visitorAddressHeader)); ok {
			return clientKey(addr)
		}
	}
	if addr, ok := parseAddress(r.Header.Get(proxyClientHeader)); ok {
		return clientKey(addr)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if addr, ok := parseAddress(host); ok {
		return clientKey(addr)
	}
	return "unknown"
}

func parseAddress(value string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(value))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap().WithZone(""), true
}

func clientKey(addr netip.Addr) string {
	if addr.Is4() {
		return addr.String()
	}
	prefix, _ := addr.Prefix(ipv6ClientPrefixBits)
	return prefix.String()
}
