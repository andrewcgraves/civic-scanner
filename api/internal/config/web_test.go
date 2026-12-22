package config

import "testing"

func TestLoadWebUnsetIsEmpty(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("PUBLIC_WEB_URL", "")
	t.Setenv("VISITOR_ADDRESS_SECRET", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Web != (Web{}) {
		t.Errorf("Web = %+v, want empty", cfg.Web)
	}
}

func TestLoadWebPublicURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for value, want := range map[string]string{
		"https://civicscanner.org":       "https://civicscanner.org",
		" https://civicscanner.org/ ":    "https://civicscanner.org",
		"http://localhost:3000":          "http://localhost:3000",
		"https://example.com:65535":      "https://example.com:65535",
		"https://example.com/civic/":     "https://example.com/civic",
		"https://preview.example.com///": "https://preview.example.com",
	} {
		t.Setenv("PUBLIC_WEB_URL", value)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("PUBLIC_WEB_URL=%q: %v", value, err)
		}
		if cfg.Web.PublicURL != want {
			t.Errorf("PUBLIC_WEB_URL=%q: PublicURL = %q, want %q", value, cfg.Web.PublicURL, want)
		}
	}
}

func TestLoadWebErrors(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for _, value := range []string{
		"civicscanner.org",
		"javascript:alert(1)",
		"ftp://example.com",
		"https://",
		"https://user:pass@example.com",
		"https://example.com/?a=1",
		"https://example.com/?",
		"https://example.com/#top",
		"https://exa mple.com",
		"https://example.com:0",
		"https://example.com:65536",
		"https://example.com:99999",
	} {
		t.Setenv("PUBLIC_WEB_URL", value)
		if _, err := Load(); err == nil {
			t.Errorf("PUBLIC_WEB_URL=%q: expected an error", value)
		}
	}
}

func TestLoadWebVisitorSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	secret := "0123456789abcdef0123456789abcdef"
	t.Setenv("VISITOR_ADDRESS_SECRET", " "+secret+" ")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Web.VisitorSecret.Reveal() != secret {
		t.Errorf("VisitorSecret = %q, want the trimmed value", cfg.Web.VisitorSecret.Reveal())
	}
}

func TestLoadWebRejectsAShortVisitorSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("VISITOR_ADDRESS_SECRET", "too-short")
	if _, err := Load(); err == nil {
		t.Error("expected an error for a visitor secret under 32 characters")
	}
}
