package confluenceplugin

import (
	"testing"

	"github.com/c4rth/conf2md/internal/flavor"
)

func gfmFlavor(t *testing.T) flavor.Flavor {
	t.Helper()
	f, err := flavor.Parse(flavor.MarkdownGFM)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestWithRemoteMacrosHandlesNilPage(t *testing.T) {
	resolver := NewResolver(nil)
	plugin := New(gfmFlavor(t), WithRemoteMacros(resolver, nil, "DEFAULT"))

	if plugin.resolver != resolver {
		t.Error("WithRemoteMacros() did not retain the resolver")
	}
	if plugin.space != "DEFAULT" {
		t.Errorf("WithRemoteMacros() space = %q, want DEFAULT", plugin.space)
	}
	if len(plugin.active) != 0 {
		t.Errorf("WithRemoteMacros() marked %d pages active for a nil page", len(plugin.active))
	}
}
