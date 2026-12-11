package webhooks

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

func testSealer(t *testing.T, fill byte) *Sealer {
	t.Helper()
	s, err := NewSealer(config.NewSecret(string(bytes.Repeat([]byte{fill}, config.WebhookSecretKeyBytes))), config.Secret{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewSecretIsRandomAndPrefixed(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		secret := NewSecret().Reveal()
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, SecretPrefix))
		if !strings.HasPrefix(secret, SecretPrefix) || err != nil || len(raw) != secretBytes {
			t.Fatalf("secret %q: want %s and %d base64 bytes (%v)", secret, SecretPrefix, secretBytes, err)
		}
		if seen[secret] {
			t.Fatal("a secret repeated")
		}
		seen[secret] = true
	}
}

func TestNewSecretNeverPrints(t *testing.T) {
	secret := NewSecret()
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).InfoContext(t.Context(), "x", "secret", secret)
	for _, out := range []string{fmt.Sprintf("%v %s %+v %#v", secret, secret, secret, secret), logs.String()} {
		if strings.Contains(out, secret.Reveal()) || strings.Contains(out, SecretPrefix) {
			t.Errorf("the secret was printed: %s", out)
		}
	}
}

func TestSealOpensOnlyForTheSameSubscriptionAndKey(t *testing.T) {
	s := testSealer(t, 1)
	id := uuid.New()
	secret := NewSecret()
	sealed, err := s.Seal(store.WebhookSubscriptionID{UUID: id}, secret)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(secret.Reveal())) || bytes.Contains(sealed, []byte(strings.TrimPrefix(secret.Reveal(), SecretPrefix))) {
		t.Fatal("the sealed value contains the secret")
	}
	opened, err := s.Open(store.WebhookSubscriptionID{UUID: id}, sealed)
	if err != nil || opened.Reveal() != secret.Reveal() {
		t.Fatalf("Open = %v, %v", opened, err)
	}
	again, err := s.Seal(store.WebhookSubscriptionID{UUID: id}, secret)
	if err != nil || bytes.Equal(again, sealed) {
		t.Errorf("sealing twice gave the same bytes (%v): the nonce is not random", err)
	}

	if _, err := s.Open(store.WebhookSubscriptionID{UUID: uuid.New()}, sealed); !errors.Is(err, ErrUnreadable) {
		t.Errorf("another subscription's id: err = %v, want ErrUnreadable", err)
	}
	if _, err := testSealer(t, 2).Open(store.WebhookSubscriptionID{UUID: id}, sealed); !errors.Is(err, ErrUnreadable) {
		t.Errorf("another key: err = %v, want ErrUnreadable", err)
	}
	for name, bad := range map[string][]byte{
		"empty":       nil,
		"short":       sealed[:10],
		"version":     append([]byte{9}, sealed[1:]...),
		"tampered":    append(append([]byte{}, sealed[:len(sealed)-1]...), sealed[len(sealed)-1]^1),
		"truncated":   sealed[:len(sealed)-1],
		"only header": sealed[:1+12],
	} {
		if _, err := s.Open(store.WebhookSubscriptionID{UUID: id}, bad); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: err = %v, want ErrUnreadable", name, err)
		}
	}
}

func TestSealerOpensASecretSealedBeforeTypedSubscriptionIDs(t *testing.T) {
	s, err := NewSealer(config.NewSecret("0123456789abcdef0123456789abcdef"), config.Secret{})
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := hex.DecodeString("01319b56c158c53741a793e863374839a4237d8c31bb0641629b7d0688c56227788df5d7d328d3fa41dbfc85f585dc4fb21a63d1f1")
	if err != nil {
		t.Fatal(err)
	}
	id := store.WebhookSubscriptionID{UUID: uuid.MustParse("0b7e6a1c-3f2d-4c5e-9a8b-1d2e3f405162")}
	if opened, err := s.Open(id, sealed); err != nil || opened.Reveal() != "whsec_origin-main-secret" {
		t.Errorf("Open = %q, %v; want the secret sealed for this subscription", opened.Reveal(), err)
	}
}

func TestSealerNeedsAKey(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("k", 33)} {
		if s, err := NewSealer(config.NewSecret(key), config.Secret{}); !errors.Is(err, ErrNotConfigured) || s.Configured() {
			t.Errorf("key of %d bytes: err = %v", len(key), err)
		}
	}
	var s *Sealer
	if _, err := s.Seal(store.WebhookSubscriptionID{UUID: uuid.New()}, NewSecret()); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("nil Seal: %v", err)
	}
	if _, err := s.Open(store.WebhookSubscriptionID{UUID: uuid.New()}, []byte{1}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("nil Open: %v", err)
	}
	if _, _, err := s.Reseal(store.WebhookSubscriptionID{UUID: uuid.New()}, []byte{1}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("nil Reseal: %v", err)
	}
	if _, err := NewSealer(testKey(1), config.NewSecret("short")); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("short previous key: err = %v", err)
	}
}

func testKey(fill byte) config.Secret {
	return config.NewSecret(string(bytes.Repeat([]byte{fill}, config.WebhookSecretKeyBytes)))
}

func TestRotatedSealerOpensBothKeysAndSealsUnderTheCurrentOne(t *testing.T) {
	old := testSealer(t, 1)
	rotated, err := NewSealer(testKey(2), testKey(1))
	if err != nil {
		t.Fatal(err)
	}
	onlyNew := testSealer(t, 2)
	id := uuid.New()
	secret := NewSecret()

	underOld, err := old.Seal(store.WebhookSubscriptionID{UUID: id}, secret)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := rotated.Open(store.WebhookSubscriptionID{UUID: id}, underOld); err != nil || opened.Reveal() != secret.Reveal() {
		t.Fatalf("rotated Open of a secret sealed under the previous key = %v", err)
	}
	if _, err := rotated.Open(store.WebhookSubscriptionID{UUID: uuid.New()}, underOld); !errors.Is(err, ErrUnreadable) {
		t.Errorf("rotated Open with another subscription's id: err = %v, want ErrUnreadable", err)
	}

	underNew, err := rotated.Seal(store.WebhookSubscriptionID{UUID: id}, secret)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := onlyNew.Open(store.WebhookSubscriptionID{UUID: id}, underNew); err != nil || opened.Reveal() != secret.Reveal() {
		t.Fatalf("a secret sealed by the rotated sealer does not open under the current key alone: %v", err)
	}
	if _, err := old.Open(store.WebhookSubscriptionID{UUID: id}, underNew); !errors.Is(err, ErrUnreadable) {
		t.Errorf("a secret sealed by the rotated sealer opens under the previous key: %v", err)
	}

	resealed, changed, err := rotated.Reseal(store.WebhookSubscriptionID{UUID: id}, underOld)
	if err != nil || !changed {
		t.Fatalf("Reseal of a previous-key secret = changed %v, %v", changed, err)
	}
	if opened, err := onlyNew.Open(store.WebhookSubscriptionID{UUID: id}, resealed); err != nil || opened.Reveal() != secret.Reveal() {
		t.Fatalf("the resealed secret does not open under the current key alone: %v", err)
	}
	if same, changed, err := rotated.Reseal(store.WebhookSubscriptionID{UUID: id}, underNew); err != nil || changed || !bytes.Equal(same, underNew) {
		t.Errorf("Reseal of a current-key secret = changed %v, %v", changed, err)
	}
	if _, _, err := rotated.Reseal(store.WebhookSubscriptionID{UUID: id}, append([]byte{sealVersion}, bytes.Repeat([]byte{3}, 40)...)); !errors.Is(err, ErrUnreadable) {
		t.Errorf("Reseal of garbage: err = %v, want ErrUnreadable", err)
	}
	if _, _, err := onlyNew.Reseal(store.WebhookSubscriptionID{UUID: id}, underOld); !errors.Is(err, ErrUnreadable) {
		t.Errorf("Reseal without a previous key of a previous-key secret: err = %v, want ErrUnreadable", err)
	}
}

func TestNormalizeEndpoint(t *testing.T) {
	for raw, want := range map[string]string{
		"https://example.com/hooks":                        "https://example.com/hooks",
		"  HTTPS://Hooks.Example.COM/In?A=1&b=B  ":         "https://hooks.example.com/In?A=1&b=B",
		"https://example.com":                              "https://example.com",
		"https://example.com:8443/x":                       "https://example.com:8443/x",
		"https://[2001:db8::1]/x":                          "https://[2001:db8::1]/x",
		"https://xn--mnchen-3ya.de/hook":                   "https://xn--mnchen-3ya.de/hook",
		"https://example.com/a%20b":                        "https://example.com/a%20b",
		"https://example.com/" + strings.Repeat("a", 2000): "https://example.com/" + strings.Repeat("a", 2000),
	} {
		got, problem := NormalizeEndpoint(raw)
		if problem != nil || got != want {
			t.Errorf("NormalizeEndpoint(%q) = %q, %v; want %q", raw, got, problem, want)
		}
	}
}

func TestNormalizeEndpointRefuses(t *testing.T) {
	for raw, code := range map[string]string{
		"":    "required",
		"   ": "required",
		"https://example.com/" + strings.Repeat("a", MaxEndpointBytes): "too_long",
		"https://example.com/a b":                                      "invalid_url",
		"https://example.com/\x00":                                     "invalid_url",
		"https://example.com/\xff":                                     "invalid_url",
		"https://example.com/a\u00a0b":                                 "invalid_url",
		"example.com/hooks":                                            "invalid_url",
		"/hooks":                                                       "invalid_url",
		"https://":                                                     "invalid_url",
		"https:///hooks":                                               "invalid_url",
		"https:example.com":                                            "invalid_url",
		"https://:443/x":                                               "invalid_url",
		"https://example.com:0/x":                                      "invalid_url",
		"https://example.com:70000/x":                                  "invalid_url",
		"https://example.com:abc/x":                                    "invalid_url",
		"http://example.com/hooks":                                     "unsupported_scheme",
		"ftp://example.com/hooks":                                      "unsupported_scheme",
		"javascript:alert(1)":                                          "unsupported_scheme",
		"https://user:pass@example.com/":                               "credentials",
		"https://user@example.com/":                                    "credentials",
		"https://example.com/hooks#top":                                "fragment",
		"https://example.com/hooks#":                                   "fragment",
	} {
		got, problem := NormalizeEndpoint(raw)
		if problem == nil || problem.Code != code || got != "" {
			t.Errorf("NormalizeEndpoint(%q) = %q, %+v; want code %s", raw, got, problem, code)
			continue
		}
		if problem.Error() == "" {
			t.Errorf("%q: message %q", raw, problem.Error())
		}
	}
}
