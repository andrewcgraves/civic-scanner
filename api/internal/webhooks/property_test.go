package webhooks_test

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

func endpointLike() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		scheme := rapid.SampledFrom([]string{"https://", "HTTPS://", "HtTpS://", "http://", "", "https:"}).Draw(t, "scheme")
		user := rapid.SampledFrom([]string{"", "", "", "u@", "u:p@"}).Draw(t, "user")
		labels := rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9]([a-zA-Z0-9-]{0,8}[a-zA-Z0-9])?|xn--[a-z0-9]{2,6}|MÜNCHEN|[0-9]{1,3}`), 1, 4).Draw(t, "labels")
		host := strings.Join(labels, ".")
		if rapid.Bool().Draw(t, "ipv6") {
			host = rapid.SampledFrom([]string{"[::1]", "[2001:DB8::1]", "[fe80::1%25eth0]"}).Draw(t, "ipv6 host")
		}
		port := rapid.SampledFrom([]string{"", "", ":443", ":8443", ":0", ":65536", ":", ":x"}).Draw(t, "port")
		path := strings.Join(rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9._~-]{0,6}|%[0-9a-fA-F]{2}|\.\.|%2F|%25`), 0, 4).Draw(t, "path"), "/")
		query := rapid.SampledFrom([]string{"", "?a=1", "?A=%41&b", "?"}).Draw(t, "query")
		fragment := rapid.SampledFrom([]string{"", "", "#f"}).Draw(t, "fragment")
		return rapid.SampledFrom([]string{"", " ", "\t"}).Draw(t, "pad") + scheme + user + host + port + "/" + path + query + fragment
	})
}

func plausibleEndpoint() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		scheme := rapid.SampledFrom([]string{"https://", "HTTPS://", "HtTpS://"}).Draw(t, "scheme")
		labels := rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z][a-zA-Z0-9-]{0,8}[a-zA-Z0-9]`), 1, 3).Draw(t, "labels")
		port := rapid.SampledFrom([]string{"", ":443", ":8443"}).Draw(t, "port")
		path := strings.Join(rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9._~-]{0,6}|%[0-9a-fA-F]{2}`), 0, 4).Draw(t, "path"), "/")
		query := rapid.SampledFrom([]string{"", "?a=1", "?A=%41&b"}).Draw(t, "query")
		return scheme + strings.Join(labels, ".") + ".org" + port + "/" + path + query
	})
}

func TestNormalizeEndpointIsIdempotent(t *testing.T) {
	var drawn, accepted int
	rapid.Check(t, func(t *rapid.T) {
		drawn++
		raw := rapid.OneOf(plausibleEndpoint(), endpointLike(), rapid.String()).Draw(t, "raw")
		once, problem := webhooks.NormalizeEndpoint(raw)
		if problem != nil {
			return
		}
		accepted++
		twice, problem := webhooks.NormalizeEndpoint(once)
		if problem != nil || twice != once {
			t.Fatalf("NormalizeEndpoint(%q) = %q, but normalizing that gave %q, %+v", raw, once, twice, problem)
		}
	})
	if accepted*5 < drawn {
		t.Errorf("%d of %d draws were accepted, want at least a fifth: the property holds only for accepted input", accepted, drawn)
	}
}
