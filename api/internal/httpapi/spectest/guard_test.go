package spectest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func apiRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the working directory")
		}
		dir = parent
	}
}

func TestEveryTestRouterIsSpecChecked(t *testing.T) {
	root := apiRoot(t)
	fset := token.NewFileSet()
	scanned := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		scanned++
		for _, pos := range uncheckedRouters(file) {
			t.Errorf("%s: a router built outside spectest.Checked serves requests the spec never checks", fset.Position(pos))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 100 {
		t.Fatalf("scanned %d test files under %s, want the whole module", scanned, root)
	}
}

func TestUncheckedRoutersFindsEveryEscape(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		want      int
	}{
		{"wrapped", `package httpapi; func f() { spectest.Checked(t, NewRouter(h, l)) }`, 0},
		{"wrapped from outside", `package jobs; func f() { spectest.Checked(t, httpapi.NewRouter(h, l)) }`, 0},
		{"inspected as a chi.Mux", `package httpapi; func f() { mux, ok := NewRouter(h, l).(*chi.Mux) }`, 0},
		{"bare", `package httpapi; func f() { srv := httptest.NewServer(newRouter(h, l, a, r)) }`, 1},
		{"bare from outside", `package jobs; func f() { srv := httptest.NewServer(httpapi.NewRouter(h, l)) }`, 1},
		{"asserted to a handler", `package httpapi; func f() { h := NewRouter(h, l).(http.Handler) }`, 1},
		{"wrapped by something else", `package httpapi; func f() { other(t, NewRouter(h, l)) }`, 1},
		{"another package's NewRouter", `package jobs; func f() { r := legacy.NewRouter(doc); c := chi.NewRouter(); n := NewRouter() }`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "x_test.go", tt.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(uncheckedRouters(file)); got != tt.want {
				t.Errorf("unchecked = %d, want %d", got, tt.want)
			}
		})
	}
}

func uncheckedRouters(file *ast.File) []token.Pos {
	var found []token.Pos
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok && isRouterConstructor(file.Name.Name, call) && !servedThroughSpecCheck(call, stack[len(stack)-1]) {
			found = append(found, call.Pos())
		}
		stack = append(stack, n)
		return true
	})
	return found
}

func isRouterConstructor(pkg string, call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return pkg == "httpapi" && (fun.Name == "NewRouter" || fun.Name == "newRouter")
	case *ast.SelectorExpr:
		return isSelector(fun, "httpapi", "NewRouter")
	}
	return false
}

func servedThroughSpecCheck(call *ast.CallExpr, parent ast.Node) bool {
	switch parent := parent.(type) {
	case *ast.CallExpr:
		fun, ok := parent.Fun.(*ast.SelectorExpr)
		return ok && isSelector(fun, "spectest", "Checked") && slices.Contains(parent.Args, ast.Expr(call))
	case *ast.TypeAssertExpr:
		star, ok := parent.Type.(*ast.StarExpr)
		if !ok {
			return false
		}
		sel, ok := star.X.(*ast.SelectorExpr)
		return ok && isSelector(sel, "chi", "Mux")
	}
	return false
}

func isSelector(sel *ast.SelectorExpr, pkg, name string) bool {
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == pkg && sel.Sel.Name == name
}
