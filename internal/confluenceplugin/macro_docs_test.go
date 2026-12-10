package confluenceplugin

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// renderedByParent lists documented macros that have no case of their own
// because their parent macro renders them.
var renderedByParent = map[string]bool{"column": true}

func dispatchedMacroNames(t *testing.T) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "render_ac_structuredmacro.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "renderAcStructuredMacro" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			clause, ok := n.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, expr := range clause.List {
				if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					name, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					names[name] = true
				}
			}
			return true
		})
	}
	if len(names) == 0 {
		t.Fatal("no macro names found in renderAcStructuredMacro")
	}
	return names
}

// TestMacroDocsMatchDispatcher keeps MACROS_TAGS.md in sync with the
// renderAcStructuredMacro switch.
func TestMacroDocsMatchDispatcher(t *testing.T) {
	data, err := os.ReadFile("../../MACROS_TAGS.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	code := regexp.MustCompile("`([^`]+)`")

	documented := map[string]bool{}
	for _, match := range code.FindAllStringSubmatch(doc, -1) {
		documented[match[1]] = true
	}
	dispatched := dispatchedMacroNames(t)

	for name := range dispatched {
		if !documented[name] {
			t.Errorf("macro %q is handled in renderAcStructuredMacro but missing from MACROS_TAGS.md", name)
		}
	}

	for line := range strings.SplitSeq(doc, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 5 {
			continue
		}
		status := strings.TrimSpace(cells[4])
		if !strings.HasPrefix(status, "Supported") && !strings.HasPrefix(status, "Partial") {
			continue
		}
		for _, match := range code.FindAllStringSubmatch(cells[3], -1) {
			if name := match[1]; !dispatched[name] && !renderedByParent[name] {
				t.Errorf("MACROS_TAGS.md marks %q as %s but renderAcStructuredMacro has no case for it", name, status)
			}
		}
	}
}
