package converter

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"conf2md/internal/confluence"
	"conf2md/internal/goconfluence"
)

func TestExpandedAttachmentsAvoidListingRequestsAndExportsStayClean(t *testing.T) {
	var pages, downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/content/page":
			pages.Add(1)
			_ = json.NewEncoder(w).Encode(goconfluence.Content{
				ID: "page", Title: "Page",
				Body: goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>Page</p>"}},
				Children: &goconfluence.Children{
					Page: &goconfluence.Search{},
					Attachment: &goconfluence.Search{Results: []goconfluence.Results{{
						ID: "attachment", Title: "image.png",
						Links: &goconfluence.Links{Download: "/download"},
					}}},
				},
			})
		case "/download":
			downloads.Add(1)
			_, _ = w.Write([]byte("image"))
		default:
			t.Errorf("unexpected extra request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api, err := goconfluence.NewAPIWithClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	options := ExportOptions{Page: "page", OutputDir: t.TempDir()}
	export := func() {
		t.Helper()
		if err := ConvertConfluenceToMarkdown(t.Context(), options, confluence.NewSource(api)); err != nil {
			t.Fatal(err)
		}
	}
	export()
	stale := filepath.Join(options.OutputDir, "docs", "stale.md")
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	export()
	if pages.Load() != 2 || downloads.Load() != 2 {
		t.Errorf("requests: %d pages, %d downloads; want 2 of each and no listing requests",
			pages.Load(), downloads.Load())
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("clean export retained a stale file: %v", err)
	}
	target := filepath.Join(options.OutputDir, "docs", "attachments", "image.png")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "image" {
		t.Errorf("attachment content = %q", data)
	}
}
