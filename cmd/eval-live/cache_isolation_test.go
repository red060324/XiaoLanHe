package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// TestEvalLiveWiresZeroReplyOrKBSearchCaches locks the compile-time/wiring
// isolation invariant: cmd/eval-live must use cache-free knowledgefactory.Build
// and must never wire ReplyCache or SearchCache onto UnifiedAssistant or Graphiti.
func TestEvalLiveWiresZeroReplyOrKBSearchCaches(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatalf("parse cmd/eval-live/main.go: %v", err)
	}

	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if strings.HasSuffix(path, "internal/knowledge/repository/redis") {
			t.Fatalf("cmd/eval-live must not import knowledge/repository/redis (%s)", path)
		}
	}

	var sawDefaultKnowledgeBuild bool
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "Build":
			if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == "knowledgefactory" {
				sawDefaultKnowledgeBuild = true
			}
		case "BuildWithOptions", "WithReplyCache", "NewReplyCache", "NewSearchCache":
			t.Errorf("cmd/eval-live must not wire reply/search cache via %s", sel.Sel.Name)
		}
		return true
	})

	if !sawDefaultKnowledgeBuild {
		t.Fatal("expected cmd/eval-live/main.go to call cache-free knowledgefactory.Build")
	}
}
