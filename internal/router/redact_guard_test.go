package router

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// rawErrorCalls returns the position of every ".Error()" call in f. Router
// decisions are persisted and returned to callers, so the text of an error
// (which can embed endpoints, SQL or credentials) must only travel through
// redactError, never through string concatenation.
func rawErrorCalls(fset *token.FileSet, f *ast.File) []token.Position {
	var out []token.Position
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if ok && sel.Sel.Name == "Error" {
			out = append(out, fset.Position(call.Pos()))
		}
		return true
	})
	return out
}

// TestRawErrorTextStaysOutOfRouterSources is the static side of the redaction
// rule: F1 shipped because decisioner.go was the one caller-facing path that
// forgot redactError. The guard runs in this package, so plain `go test ./...`
// and the coverage gate both enforce it.
func TestRawErrorTextStaysOutOfRouterSources(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, pos := range rawErrorCalls(fset, f) {
			t.Errorf("%s: raw .Error() must not build a caller-visible string; use redactError()", pos)
		}
	}
	if checked == 0 {
		t.Fatal("guard scanned no non-test sources")
	}
}

// TestRawErrorGuardDetectsLeaks is the positive control: a guard that cannot
// see a deliberately leaky fragment would pass vacuously.
func TestRawErrorGuardDetectsLeaks(t *testing.T) {
	const src = `package router

func leak(err error) string { return "failed: " + err.Error() }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "synthetic.go", src, 0)
	if err != nil {
		t.Fatalf("parse synthetic source: %v", err)
	}
	if got := rawErrorCalls(fset, f); len(got) != 1 {
		t.Fatalf("guard found %d raw .Error() calls, want 1", len(got))
	}
}
