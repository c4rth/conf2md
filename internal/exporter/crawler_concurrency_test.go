package exporter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/mkdocs"
)

// treeTestSource serves a root page with numbered children; later children answer first.
type treeTestSource struct {
	recordingPageSource
	count        int
	failChild    string
	active, peak atomic.Int32
}

func (s *treeTestSource) GetPage(_ context.Context, pageID string, _ bool) (*goconfluence.Content, error) {
	now := s.active.Add(1)
	defer s.active.Add(-1)
	for {
		peak := s.peak.Load()
		if now <= peak || s.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	if pageID == "root" {
		children := &goconfluence.Search{}
		for i := range s.count {
			children.Results = append(children.Results, goconfluence.Results{ID: fmt.Sprintf("c%d", i), Title: fmt.Sprintf("Child %d", i)})
		}
		return &goconfluence.Content{ID: "root", Title: "Root", Children: &goconfluence.Children{Page: children}}, nil
	}
	var index int
	_, _ = fmt.Sscanf(pageID, "c%d", &index)
	time.Sleep(time.Duration(s.count-index) * 5 * time.Millisecond)
	if pageID == s.failChild {
		return nil, errors.New("page lookup failed")
	}
	return &goconfluence.Content{ID: pageID, Title: "Child " + pageID[1:], Children: &goconfluence.Children{Page: &goconfluence.Search{}}}, nil
}

type lockedTestWriter struct {
	recordingOutputWriter
	mu sync.Mutex
}

func (w *lockedTestWriter) WriteFile(path string, data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.recordingOutputWriter.WriteFile(path, data)
}

type staticRenderer struct{}

func (staticRenderer) Render(context.Context, *goconfluence.Content, string) (RenderResult, error) {
	return RenderResult{Markdown: []byte("page")}, nil
}

func crawlTestTree(t *testing.T, source *treeTestSource, concurrency int) (*mkdocs.Node, *lockedTestWriter, error) {
	t.Helper()
	output := &lockedTestWriter{files: map[string][]byte{}, json: map[string]any{}}
	options := ExportOptions{OutputDir: "out", ExportChildren: true, Concurrency: concurrency}
	crawler := newCrawlerWithDependencies(source, staticRenderer{}, output, options)
	root := mkdocs.New("root", "root")
	err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "root",
		mkDoc:     root,
	})
	return root, output, err
}

func TestConcurrentChildCrawlKeepsNavigationOrder(t *testing.T) {
	source := &treeTestSource{count: 8}
	root, output, err := crawlTestTree(t, source, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(output.files) != 9 {
		t.Errorf("wrote %d pages, want 9", len(output.files))
	}
	if peak := source.peak.Load(); peak < 2 || peak > 4 {
		t.Errorf("peak parallel page exports = %d, want between 2 and 4", peak)
	}
	var titles []string
	for _, child := range root.Children[0].Children {
		titles = append(titles, child.Title)
	}
	want := "Child 0,Child 1,Child 2,Child 3,Child 4,Child 5,Child 6,Child 7"
	if got := strings.Join(titles, ","); got != want {
		t.Errorf("navigation order = %s, want %s", got, want)
	}
}

func TestSequentialChildCrawlByDefault(t *testing.T) {
	source := &treeTestSource{count: 4}
	if _, _, err := crawlTestTree(t, source, 0); err != nil {
		t.Fatal(err)
	}
	if peak := source.peak.Load(); peak != 1 {
		t.Errorf("peak parallel page exports = %d, want 1", peak)
	}
}

func TestConcurrentChildCrawlReportsTheFailingChild(t *testing.T) {
	source := &treeTestSource{count: 6, failChild: "c2"}
	_, _, err := crawlTestTree(t, source, 3)
	if err == nil || !strings.Contains(err.Error(), "Child 2") || !strings.Contains(err.Error(), "page lookup failed") {
		t.Fatalf("error = %v, want the failure of child 2", err)
	}
}
