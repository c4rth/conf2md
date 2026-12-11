package exporter

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

func TestFailureCollector(t *testing.T) {
	boom := errors.New("boom")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	t.Run("add records errors and ignores nil", func(t *testing.T) {
		var f failureCollector
		if err := f.add(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		if err := f.add(context.Background(), boom); err != nil {
			t.Fatal(err)
		}
		partial, ok := errors.AsType[*PartialSuccessError](f.err())
		if !ok || len(partial.Failures()) != 1 {
			t.Fatalf("err() = %v, want one recorded failure", f.err())
		}
	})

	t.Run("cancellation stops instead of recording", func(t *testing.T) {
		var f failureCollector
		if err := f.add(cancelled, boom); !errors.Is(err, context.Canceled) {
			t.Errorf("add() = %v, want context.Canceled", err)
		}
		if err := f.tolerate(cancelled, NewPartialSuccessError(boom)); !errors.Is(err, context.Canceled) {
			t.Errorf("tolerate() = %v, want context.Canceled", err)
		}
		if f.err() != nil {
			t.Errorf("err() = %v, want nil", f.err())
		}
	})

	t.Run("tolerate flattens partial errors and passes others through", func(t *testing.T) {
		var f failureCollector
		if err := f.tolerate(context.Background(), NewPartialSuccessError(boom, boom)); err != nil {
			t.Fatal(err)
		}
		if err := f.tolerate(context.Background(), boom); !errors.Is(err, boom) {
			t.Errorf("tolerate() = %v, want the original error", err)
		}
		partial, ok := errors.AsType[*PartialSuccessError](f.err())
		if !ok || len(partial.Failures()) != 2 {
			t.Fatalf("err() = %v, want two flattened failures", f.err())
		}
	})
}

func TestDownloadAttachmentReturnsErrorWithoutLoggingError(t *testing.T) {
	var logs bytes.Buffer
	logger := zerolog.New(&logs)

	source, output, _ := newStreamingTestSetup(1, 1, "file0.bin")
	exporter := newAttachmentExporter(ExportOptions{OutputDir: "out", Concurrency: 1}, source, output, logger)

	err := exporter.downloadAttachment(context.Background(), "docs", goconfluence.Results{
		ID:    "file0.bin",
		Title: "file0.bin",
		Links: &goconfluence.Links{Download: "/file0.bin"},
	}, "page")
	if err == nil {
		t.Fatal("downloadAttachment() = nil, want error")
	}
	if strings.Contains(logs.String(), `"level":"error"`) {
		t.Errorf("downloadAttachment() logged an error event in addition to returning it: %s", logs.String())
	}
}

func TestConvertGliffyAttachmentLogsWarnings(t *testing.T) {
	var logs bytes.Buffer
	logger := zerolog.New(&logs)
	output := &recordingOutputWriter{files: map[string][]byte{}, json: map[string]any{}}
	exporter := newAttachmentExporter(ExportOptions{OutputDir: "out"}, nil, output, logger)

	diagram := []byte(`{"version":"1.0","stage":{"objects":[null]}}`)
	err := exporter.convertGliffyAttachment("docs", goconfluence.Results{Title: "diagram"}, diagram)
	if err != nil {
		t.Fatalf("convertGliffyAttachment() = %v, want nil", err)
	}
	if !strings.Contains(logs.String(), `"level":"warn"`) || !strings.Contains(logs.String(), "null Gliffy object ignored") {
		t.Errorf("convertGliffyAttachment() logs = %s, want warn event with Gliffy warning", logs.String())
	}
}
