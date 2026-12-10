package confluenceplugin

import "testing"

func TestWithRemoteMacrosHandlesNilPage(t *testing.T) {
	resolver := NewResolver(nil)
	plugin := New("gfm", WithRemoteMacros(resolver, nil, "DEFAULT"))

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
