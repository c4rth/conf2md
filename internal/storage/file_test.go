package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "A  ----B.txt", want: "a-b.txt"},
		{name: " .hidden ", want: "hidden"},
		{name: "----", want: "untitled"},
		{name: "...", want: "untitled"},
		{name: "Café Crème!", want: "café-crème"},
		{name: "é漢字", want: "é漢字"},
		{name: "Привет мир", want: "привет-мир"},
		{name: "CON", want: "_con"},
		{name: "nul.txt", want: "_nul.txt"},
		{name: "COM1", want: "_com1"},
		{name: "console", want: "console"},
		{name: "../../etc/passwd", want: "etc-passwd"},
		{name: strings.Repeat("é", 200) + ".png", want: strings.Repeat("é", 58) + ".png"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SanitizeFilename(tt.name); got != tt.want {
				t.Errorf("SanitizeFilename(%q) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

func TestWriteJSONFilePreservesFormattingAndExistingFileOnError(t *testing.T) {
	target := filepath.Join(t.TempDir(), "nested", "page.json")
	value := struct {
		HTML string `json:"html"`
	}{HTML: "<tag>&"}

	if err := WriteJSONFile(target, value); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "{\n  \"html\": \"<tag>&\"\n}\n"; got != want {
		t.Errorf("JSON output = %q, want %q", got, want)
	}

	if err := os.WriteFile(target, []byte("existing"), filePerm); err != nil {
		t.Fatal(err)
	}
	err = WriteJSONFile(target, map[string]any{"invalid": make(chan int)})
	if _, ok := errors.AsType[*json.UnsupportedTypeError](err); !ok ||
		!strings.Contains(err.Error(), fmt.Sprintf("write %q: encode JSON", target)) {
		t.Fatalf("WriteJSONFile() error = %v, want destination, JSON operation and wrapped unsupported-type error", err)
	}
	data, err = os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "existing" {
		t.Errorf("existing file changed after encoding error: %q", data)
	}
}

func TestWriteFileAtomicallyReplacesContentsAndPreservesPermissions(t *testing.T) {
	target := filepath.Join(t.TempDir(), "page.md")
	if err := os.WriteFile(target, []byte("old contents"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WriteFile(target, []byte("new contents")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new contents" {
		t.Errorf("WriteFile() contents = %q, want %q", data, "new contents")
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
		t.Errorf("WriteFile() mode = %04o, want %04o", got, want)
	}
}

func TestWriteFileAtomicKeepsExistingContentsOnWriteError(t *testing.T) {
	target := filepath.Join(t.TempDir(), "page.md")
	if err := os.WriteFile(target, []byte("existing"), filePerm); err != nil {
		t.Fatal(err)
	}

	writeErr := errors.New("write failed")
	err := writeFileAtomic(target, func(w io.Writer) error {
		if _, err := io.WriteString(w, "partial"); err != nil {
			return err
		}
		return writeErr
	}, true)
	if !errors.Is(err, writeErr) {
		t.Fatalf("writeFileAtomic() error = %v, want %v", err, writeErr)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "existing" {
		t.Errorf("existing file changed after write error: %q", data)
	}
}

func TestConcurrentWritesToSameFile(t *testing.T) {
	t.Run("streamed", func(t *testing.T) {
		testConcurrentWritesToSameFile(t, false)
	})
	t.Run("streamed-and-buffered", func(t *testing.T) {
		testConcurrentWritesToSameFile(t, true)
	})
}

func testConcurrentWritesToSameFile(t *testing.T, buffered bool) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "attachment.png")
	const workers = 12
	results := make(chan error, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			<-start
			path := target
			if runtime.GOOS == "windows" && i%2 != 0 {
				path = filepath.Join(filepath.Dir(target), "ATTACHMENT.PNG")
			}
			data := strings.Repeat(fmt.Sprintf("attachment-%02d", i), 4096)
			for range 20 {
				var err error
				if buffered && i%2 == 0 {
					err = WriteFile(path, []byte(data))
				} else {
					err = WriteFileStream(path, func(w io.Writer) error {
						_, err := io.WriteString(w, data)
						return err
					})
				}
				if err != nil {
					results <- err
					return
				}
			}
		})
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		t.Error(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	for i := range workers {
		if string(data) == strings.Repeat(fmt.Sprintf("attachment-%02d", i), 4096) {
			return
		}
	}
	t.Fatal("destination does not contain one complete attachment")
}
