package confluenceplugin

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// renderedByParent lists documented macros that have no case of their own
// because their parent macro renders them.
var renderedByParent = map[string]bool{"column": true}

func dispatchedMacroNames() map[string]bool {
	names := make(map[string]bool, len(macroRenderers))
	for name := range macroRenderers {
		names[name] = true
	}
	return names
}

// TestMacroDocsMatchDispatcher keeps MACROS_TAGS.md in sync with the
// macro renderer registry.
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
	dispatched := dispatchedMacroNames()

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
