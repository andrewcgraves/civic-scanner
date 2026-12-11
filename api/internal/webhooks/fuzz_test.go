package webhooks_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

var templateErrorCodes = []string{webhooks.TemplateTooLarge, webhooks.TemplateInvalidJSON, webhooks.TemplateInvalid, webhooks.TemplateUnknownName}

func decodeJSON(t *testing.T, data []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return v
}

func FuzzParseTemplate(f *testing.F) {
	testdata := os.DirFS("testdata")
	files, err := fs.Glob(testdata, "*/*.json")
	if err != nil || len(files) == 0 {
		f.Fatalf("no seeds: %v", err)
	}
	for _, name := range files {
		data, err := fs.ReadFile(testdata, name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(data))
	}
	f.Add(fullTemplate)
	f.Add(`{"a":"{{agency.name","b":1}`)
	f.Add(`{"a":"x"} {}`)
	f.Add(`{"{{event.id}}":1}`)
	f.Add(`{"a":1,"a":2}`)
	event, err := webhooks.SampleEvent(store.EventAgendaChanged, "la-metro", `LA "Metro" <b>`, time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, src string) {
		tmpl, err := webhooks.ParseTemplate(src)
		if err != nil {
			var te *webhooks.TemplateError
			if !errors.As(err, &te) || !slices.Contains(templateErrorCodes, te.Code) || te.Message == "" {
				t.Fatalf("error %v is not a TemplateError with a known code", err)
			}
			return
		}
		rendered, err := tmpl.Render(event)
		if errors.Is(err, webhooks.ErrRenderedTemplateTooLarge) {
			return
		}
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if !json.Valid(rendered) || rendered[0] != '{' {
			t.Fatalf("rendered %q is not a JSON object", rendered)
		}
		if !strings.Contains(src, "{{") && !reflect.DeepEqual(decodeJSON(t, rendered), decodeJSON(t, []byte(src))) {
			t.Fatalf("a template without placeholders rendered %s, not %s", rendered, src)
		}
	})
}

var endpointErrorCodes = []string{"required", "too_long", "invalid_url", "unsupported_scheme", "credentials", "fragment"}

func FuzzNormalizeEndpoint(f *testing.F) {
	for _, seed := range []string{
		"https://hooks.slack.com/services/T000/B000/XXXX",
		"HTTPS://Example.COM:8443/hooks?x=1",
		"https://user:pass@example.com/",
		"https://example.com/#frag",
		"http://example.com",
		"https://[::1]:443/",
		"https://example.com:99999",
		" https://example.com/a%20b ",
		"https:example.com",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got, problem := webhooks.NormalizeEndpoint(raw)
		if problem != nil {
			if got != "" || !slices.Contains(endpointErrorCodes, problem.Code) || problem.Message == "" {
				t.Fatalf("NormalizeEndpoint(%q) = %q, %+v", raw, got, problem)
			}
			return
		}
		u, err := url.Parse(got)
		switch {
		case err != nil:
			t.Fatalf("%q normalized to %q, which does not parse: %v", raw, got, err)
		case u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || strings.Contains(got, "#"):
			t.Fatalf("%q normalized to %q", raw, got)
		case u.Host != strings.ToLower(u.Host):
			t.Fatalf("%q normalized to %q, whose host is not lower case", raw, got)
		case len(got) > webhooks.MaxEndpointBytes:
			t.Fatalf("%q normalized to %d bytes", raw, len(got))
		}
		again, problem := webhooks.NormalizeEndpoint(got)
		if problem != nil || again != got {
			t.Fatalf("normalizing %q again gave %q, %+v", got, again, problem)
		}
	})
}
