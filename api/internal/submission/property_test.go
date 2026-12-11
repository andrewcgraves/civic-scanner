package submission

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func nameLike() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		words := rapid.SliceOfN(rapid.OneOf(rapid.StringMatching(`[A-Za-z0-9&'.,-]{1,12}`), rapid.StringOf(rapid.Rune())), 0, 6).Draw(t, "words")
		gaps := rapid.SampledFrom([]string{" ", "  ", "\t", "\n", " ", "　", ""}).Draw(t, "gap")
		return gaps + strings.Join(words, gaps) + gaps
	})
}

func websiteLike() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		scheme := rapid.SampledFrom([]string{"https://", "HTTP://", "http://", "", "ftp://", "mailto:"}).Draw(t, "scheme")
		labels := rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9]([a-zA-Z0-9-]{0,8}[a-zA-Z0-9])?|xn--[a-z0-9]{2,8}|münchen|WWW|www`), 1, 4).Draw(t, "labels")
		tld := rapid.SampledFrom([]string{".org", ".gov", ".NET", ".de", ".xn--p1ai", ".test", ".local", ".1", "", "."}).Draw(t, "tld")
		port := rapid.SampledFrom([]string{"", "", ":443", ":80", ":8080"}).Draw(t, "port")
		path := strings.Join(rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9._~-]{0,6}|%[0-9a-fA-F]{2}|\.\.|\.|%2F|%25|%3F`), 0, 4).Draw(t, "path"), "/")
		rest := rapid.SampledFrom([]string{"", "?utm=1", "#top", "/"}).Draw(t, "rest")
		return scheme + strings.Join(labels, ".") + tld + port + "/" + path + rest
	})
}

func plausibleName() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		words := rapid.SliceOfN(rapid.StringMatching(`[A-Za-z][A-Za-z0-9&'.,-]{0,11}`), 1, 5).Draw(t, "words")
		return strings.Join(words, rapid.SampledFrom([]string{" ", "  ", "\t"}).Draw(t, "gap"))
	})
}

func plausibleWebsite() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		scheme := rapid.SampledFrom([]string{"https://", "HTTP://", "http://", ""}).Draw(t, "scheme")
		labels := rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z][a-zA-Z0-9]{0,8}`), 1, 3).Draw(t, "labels")
		tld := rapid.SampledFrom([]string{".org", ".gov", ".NET", ".de"}).Draw(t, "tld")
		path := strings.Join(rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9._~-]{0,6}`), 0, 3).Draw(t, "path"), "/")
		return scheme + strings.Join(labels, ".") + tld + "/" + path + rapid.SampledFrom([]string{"", "?utm=1", "#top"}).Draw(t, "rest")
	})
}

func TestNormalizeNameIsIdempotent(t *testing.T) {
	var drawn, accepted int
	rapid.Check(t, func(t *rapid.T) {
		drawn++
		raw := rapid.OneOf(plausibleName(), nameLike(), rapid.String()).Draw(t, "raw")
		once, problem := NormalizeName(raw)
		if problem != nil {
			return
		}
		accepted++
		twice, problem := NormalizeName(once)
		if problem != nil || twice != once {
			t.Fatalf("NormalizeName(%q) = %q, but normalizing that gave %q, %+v", raw, once, twice, problem)
		}
	})
	if accepted*5 < drawn {
		t.Errorf("%d of %d draws were accepted, want at least a fifth: the property holds only for accepted input", accepted, drawn)
	}
}

func TestNormalizeWebsiteIsIdempotent(t *testing.T) {
	var drawn, accepted int
	rapid.Check(t, func(t *rapid.T) {
		drawn++
		raw := rapid.OneOf(plausibleWebsite(), websiteLike(), rapid.String()).Draw(t, "raw")
		once, problem := NormalizeWebsite(raw)
		if problem != nil {
			return
		}
		accepted++
		twice, problem := NormalizeWebsite(once.URL)
		if problem != nil || twice != once {
			t.Fatalf("NormalizeWebsite(%q) = %+v, but normalizing its URL gave %+v, %+v", raw, once, twice, problem)
		}
	})
	if accepted*5 < drawn {
		t.Errorf("%d of %d draws were accepted, want at least a fifth: the property holds only for accepted input", accepted, drawn)
	}
}
