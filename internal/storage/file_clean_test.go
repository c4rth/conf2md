package storage

import "testing"

func TestSanitizeFilenameCleanNamesDoNotAllocate(t *testing.T) {
	for _, name := range []string{"diagram.png", "a-b.txt", "page-1", "x.y.z", "a.-b"} {
		if got := SanitizeFilename(name); got != name {
			t.Errorf("SanitizeFilename(%q) = %q, want unchanged", name, got)
		}
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = SanitizeFilename("diagram-1.png") }); allocs != 0 {
		t.Errorf("SanitizeFilename allocated %v times for a clean name, want 0", allocs)
	}
	for _, name := range []string{"con", "nul.txt", "a--b", "-a", "a-", "a.", "A"} {
		if got := SanitizeFilename(name); got == name {
			t.Errorf("SanitizeFilename(%q) returned the name unchanged", name)
		}
	}
}
