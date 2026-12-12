package submission

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzValidate(f *testing.F) {
	for _, seed := range [][2]string{
		{"  Big Bear   Transit ", "WWW.BigBearTransit.org/"},
		{"LA Metro", "https://www.metro.net/about/board//"},
		{"München Stadtrat", "https://münchen.de"},
		{"x", "localhost"},
		{"!!", "https://192.168.0.1"},
		{"Board\u200b", "javascript:alert(1)"},
		{"Ok Name", "https://user:pw@metro.net:8443/a/../b?q#f"},
		{"Ok Name", "metro.net:443/board"},
		{"Ok Name", "https://XN--MNCHEN-3YA.DE"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, name, website string) {
		got, problems := Validate(name, website)
		_, nameErr := NormalizeName(name)
		_, siteErr := NormalizeWebsite(website)
		if want := btoi(nameErr != nil) + btoi(siteErr != nil); len(problems) != want {
			t.Fatalf("Validate(%q, %q) reported %d problems, the normalizers %d", name, website, len(problems), want)
		}
		if len(problems) > 0 {
			if got != (Submission{}) {
				t.Fatalf("a rejected submission came back as %+v", got)
			}
			for _, p := range problems {
				if (p.Field != FieldName && p.Field != FieldWebsite) || p.Code == "" || p.Message == "" {
					t.Fatalf("problem %+v", p)
				}
			}
			return
		}
		if n := utf8.RuneCountInString(got.Name); n < MinNameRunes || n > MaxNameRunes || strings.TrimSpace(got.Name) != got.Name || strings.Contains(got.Name, "  ") {
			t.Fatalf("name %q", got.Name)
		}
		if !strings.HasPrefix(got.Website, "https://") && !strings.HasPrefix(got.Website, "http://") || len(got.Website) > MaxWebsiteBytes {
			t.Fatalf("website %q", got.Website)
		}
		if !strings.Contains(got.Website, "://"+got.WebsiteKey) && !strings.Contains(got.Website, "://www."+got.WebsiteKey) {
			t.Fatalf("key %q is not the host of %q", got.WebsiteKey, got.Website)
		}
		again, problems := Validate(got.Name, got.Website)
		if len(problems) > 0 || again != got {
			t.Fatalf("validating %+v again gave %+v, %+v", got, again, problems)
		}
	})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
