package featureflags

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

var sharedWithWeb = []Key{Accounts, AgencyFeeds, AgencySubmissions, Billing, DirectedPrompts, WebhookSubscriptions}

var webOnly = []string{"agency-pages", "meeting-pages", "meeting-transcripts", "test-only-flag"}

func goKeys(t *testing.T) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "keys.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			for _, value := range spec.(*ast.ValueSpec).Values {
				key, err := strconv.Unquote(value.(*ast.CompositeLit).Elts[0].(*ast.BasicLit).Value)
				if err != nil {
					t.Fatal(err)
				}
				keys[key] = true
			}
		}
	}
	return keys
}

func webKeys(t *testing.T) map[string]bool {
	t.Helper()
	src, err := os.ReadFile("../../../web/src/lib/flags/registry.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)FLAG_KEYS = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("FLAG_KEYS not found in the web registry")
	}
	keys := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(list[1], -1) {
		keys[string(m[1])] = true
	}
	return keys
}

func TestGoAndWebRegistriesAgreeOnSharedKeys(t *testing.T) {
	inGo, inWeb := goKeys(t), webKeys(t)
	if len(inGo) == 0 || len(inWeb) == 0 {
		t.Fatalf("read %d Go keys and %d web keys", len(inGo), len(inWeb))
	}
	shared := map[string]bool{}
	for _, k := range sharedWithWeb {
		shared[k.name] = true
		if !inGo[k.name] {
			t.Errorf("%s is listed as shared but is not a Go key", k)
		}
		if !inWeb[k.name] {
			t.Errorf("%s is shared with the web but missing from web/src/lib/flags/registry.ts", k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(inWeb)) {
		switch {
		case shared[k]:
		case slices.Contains(webOnly, k):
			if inGo[k] {
				t.Errorf("%s is web-only but is also a Go key; list it as shared", k)
			}
		case inGo[k]:
			t.Errorf("%s is in both registries; list it in sharedWithWeb", k)
		default:
			t.Errorf("%s is in the web registry only; add it to the Go registry or to webOnly", k)
		}
	}
	for _, k := range webOnly {
		if !inWeb[k] {
			t.Errorf("%s is listed as web-only but is not in the web registry", k)
		}
	}
}
