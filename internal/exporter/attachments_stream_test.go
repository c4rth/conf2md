package exporter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/storage"
)

// streamingTestSource serves attachments through the streaming interface and counts parallel downloads.
type streamingTestSource struct {
	recordingPageSource
	active, peak atomic.Int32
	failures     map[string]error
}

func (s *streamingTestSource) GetAttachmentTo(_ context.Context, downloadURL string, w io.Writer) error {
	now := s.active.Add(1)
	defer s.active.Add(-1)
	for {
		peak := s.peak.Load()
		if now <= peak || s.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	time.Sleep(20 * time.Millisecond)
	if err := s.failures[downloadURL]; err != nil {
		_, _ = io.WriteString(w, "partial")
		return err
	}
	_, err := io.WriteString(w, "content of "+downloadURL)
	return err
}

type streamingTestWriter struct {
	recordingOutputWriter
	mu sync.Mutex
}

func (w *streamingTestWriter) WriteFileStream(path string, write func(io.Writer) error) error {
	var data strings.Builder
	if err := write(&data); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.files[path] = []byte(data.String())
	return nil
}

func newStreamingTestSetup(count, concurrency int, failing string) (*streamingTestSource, *streamingTestWriter, *attachmentExporter) {
	results := make([]goconfluence.Results, count)
	for i := range results {
		name := fmt.Sprintf("file%d.bin", i)
		results[i] = goconfluence.Results{ID: name, Title: name, Links: &goconfluence.Links{Download: "/" + name}}
	}
	// A repeated attachment must only be downloaded once.
	results = append(results, results[0])
	source := &streamingTestSource{failures: map[string]error{}}
	source.attachments = map[string]*goconfluence.Search{"page": {Results: results}}
	if failing != "" {
		source.failures["/"+failing] = errors.New("boom")
	}
	output := &streamingTestWriter{files: map[string][]byte{}, json: map[string]any{}}
	exporter := newAttachmentExporter(ExportOptions{OutputDir: "out", Concurrency: concurrency}, source, output, zerolog.Nop())
	return source, output, exporter
}

func TestAttachmentsAreStreamedWithBoundedConcurrency(t *testing.T) {
	source, output, exporter := newStreamingTestSetup(12, 3, "")

	err := exporter.downloadAttachments(context.Background(), "docs", &goconfluence.Content{ID: "page", Title: "Page"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(output.files) != 12 {
		t.Errorf("wrote %d attachments, want 12", len(output.files))
	}
	want := "content of /file5.bin"
	if got := string(output.files[filepath.Join("out", "docs", "attachments", "file5.bin")]); got != want {
		t.Errorf("file5.bin = %q, want %q", got, want)
	}
	if peak := source.peak.Load(); peak < 2 || peak > 3 {
		t.Errorf("peak parallel downloads = %d, want between 2 and 3", peak)
	}
}

func TestAttachmentDownloadsAreSequentialByDefault(t *testing.T) {
	source, _, exporter := newStreamingTestSetup(4, 0, "")
	if err := exporter.downloadAttachments(context.Background(), "docs", &goconfluence.Content{ID: "page"}, nil); err != nil {
		t.Fatal(err)
	}
	if peak := source.peak.Load(); peak != 1 {
		t.Errorf("peak parallel downloads = %d, want 1", peak)
	}
}

func TestConcurrentAttachmentFailureIsReportedAndOthersContinue(t *testing.T) {
	_, output, exporter := newStreamingTestSetup(6, 4, "file2.bin")

	err := exporter.downloadAttachments(context.Background(), "docs", &goconfluence.Content{ID: "page"}, nil)

	partial, ok := errors.AsType[*PartialSuccessError](err)
	if !ok || len(partial.Failures()) != 1 {
		t.Fatalf("error = %v, want a PartialSuccessError with one failure", err)
	}
	if len(output.files) != 5 {
		t.Errorf("wrote %d attachments, want 5", len(output.files))
	}
}

func TestWriteFileStreamKeepsNoPartialFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub", "file.bin")
	if err := storage.WriteFileStream(target, func(w io.Writer) error {
		_, err := io.WriteString(w, "complete")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "complete" {
		t.Fatalf("file content = %q", data)
	}

	err := storage.WriteFileStream(target, func(w io.Writer) error {
		_, _ = io.WriteString(w, "part")
		return errors.New("connection reset")
	})
	if err == nil {
		t.Fatal("expected the write error")
	}
	if data, _ := os.ReadFile(target); string(data) != "complete" {
		t.Errorf("a failed download replaced the existing file with %q", data)
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}
