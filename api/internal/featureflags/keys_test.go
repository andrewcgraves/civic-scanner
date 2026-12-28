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
	keys := map[string]bool{}
	for _, name := range []string{"SITE_FLAG_KEYS", "USER_FLAG_KEYS"} {
		list := regexp.MustCompile(`(?s)` + name + ` = \[(.*?)\]`).FindSubmatch(src)
		if list == nil {
			t.Fatalf("%s not found in the web registry", name)
		}
		for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(list[1], -1) {
			keys[string(m[1])] = true
		}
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
		if inGo[k] && !shared[k] {
			t.Errorf("%s is in both registries; list it in sharedWithWeb", k)
		}
	}
}
