package storage

import (
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkWriteJSONFile(b *testing.B) {
	value := struct {
		Page string `json:"page"`
		Body string `json:"body"`
	}{
		Page: "large-page",
		Body: strings.Repeat("x", 1<<20),
	}
	path := filepath.Join(b.TempDir(), "page.json")

	b.ReportAllocs()
	b.SetBytes(int64(len(value.Body)))
	for b.Loop() {
		if err := WriteJSONFile(path, value); err != nil {
			b.Fatal(err)
		}
	}
}
