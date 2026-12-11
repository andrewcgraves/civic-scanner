package httpclient

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNewSetsOnlyTheTimeout(t *testing.T) {
	c := New(3 * time.Second)
	if c.Timeout != 3*time.Second || c.Transport != nil || c.CheckRedirect != nil {
		t.Errorf("New = %+v, want only a 3s timeout", c)
	}
}

func TestGuardedUsesItsTransportAndRedirectPolicy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	transport := &http.Transport{}
	c := Guarded(time.Second, transport, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
	if c.Transport != transport || c.Timeout != time.Second {
		t.Fatalf("Guarded = %+v", c)
	}
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Errorf("status = %d, want the redirect itself", resp.StatusCode)
	}
}

func TestGuardedRefusesANilTransport(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Guarded with a nil transport returned a client")
		}
	}()
	Guarded(time.Second, nil, nil)
}

func TestOnlyThisPackageConstructsHTTPClients(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	here, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Dir(path) == here ||
			!strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		httpName := ""
		for _, imp := range file.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == "net/http" {
				httpName = "http"
				if imp.Name != nil {
					httpName = imp.Name.Name
				}
			}
		}
		if httpName == "" {
			return nil
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if sel, ok := lit.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Client" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == httpName {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s builds an http.Client; use httpclient.New or httpclient.Guarded", rel)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
