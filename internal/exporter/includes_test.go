package exporter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/mkdocs"
)

type includeTestSource struct {
	pages       map[string]*goconfluence.Content
	refs        map[string]string
	attachments map[string]*goconfluence.Search
	files       map[string][]byte
	search      *goconfluence.Search
	searchCalls []goconfluence.SearchQuery
	pageCalls   []string
}

func (s *includeTestSource) ResolvePageID(_ context.Context, space, title string) (string, error) {
	if id := s.refs[space+"\x00"+title]; id != "" {
		return id, nil
	}
	return "", errors.New("page not found")
}

func (s *includeTestSource) GetPage(_ context.Context, pageID string, _ bool) (*goconfluence.Content, error) {
	s.pageCalls = append(s.pageCalls, pageID)
	page := s.pages[pageID]
	if page == nil {
		return nil, errors.New("page not found")
	}
	return page, nil
}

func (s *includeTestSource) GetAttachments(_ context.Context, pageID string, expanded *goconfluence.Search) (*goconfluence.Search, error) {
	if expanded != nil {
		return expanded, nil
	}
	if attachments := s.attachments[pageID]; attachments != nil {
		return attachments, nil
	}
	return &goconfluence.Search{}, nil
}

func (s *includeTestSource) GetAttachment(_ context.Context, downloadURL string) ([]byte, error) {
	if content, ok := s.files[downloadURL]; ok {
		return content, nil
	}
	return nil, errors.New("unexpected attachment request")
}

func (s *includeTestSource) Search(_ context.Context, query goconfluence.SearchQuery) (*goconfluence.Search, error) {
	s.searchCalls = append(s.searchCalls, query)
	if s.search != nil {
		results := s.search.Results
		start := query.Start
		if start >= len(results) {
			return &goconfluence.Search{}, nil
		}
		end := min(start+query.Limit, len(results))
		return &goconfluence.Search{
			Results:   results[start:end],
			Start:     start,
			Limit:     query.Limit,
			TotalSize: len(results),
		}, nil
	}
	return &goconfluence.Search{}, nil
}

func TestCrawlerExpandsIncludeAndExcerptIncludeMacros(t *testing.T) {
	root := &goconfluence.Content{
		ID:    "root",
		Title: "Root",
		Space: &goconfluence.Space{Key: "ROOT"},
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
			<ac:structured-macro ac:name="include"><ac:parameter ac:name="">LIB:Shared</ac:parameter></ac:structured-macro>
			<ac:structured-macro ac:name="excerpt-include"><ac:parameter ac:name="">LIB:Shared</ac:parameter></ac:structured-macro>
		`}},
		Children: &goconfluence.Children{Page: &goconfluence.Search{}},
	}
	shared := &goconfluence.Content{
		ID:    "shared",
		Title: "Shared",
		Space: &goconfluence.Space{Key: "LIB"},
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
			<p>Full page opening</p>
			<ac:structured-macro ac:name="include"><ac:parameter ac:name="">LIB:Nested</ac:parameter></ac:structured-macro>
			<ac:structured-macro ac:name="excerpt"><ac:rich-text-body><p>Reusable excerpt</p></ac:rich-text-body></ac:structured-macro>
			<ac:image><ri:attachment ri:filename="shared.png"/></ac:image>
			<p>Full page ending</p>
		`}},
	}
	nested := &goconfluence.Content{
		ID:    "nested",
		Title: "Nested",
		Space: &goconfluence.Space{Key: "LIB"},
		Body:  goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>Nested content</p>"}},
	}
	source := &includeTestSource{
		pages: map[string]*goconfluence.Content{"root": root, "shared": shared, "nested": nested},
		refs:  map[string]string{"LIB\x00Shared": "shared", "LIB\x00Nested": "nested"},
		attachments: map[string]*goconfluence.Search{
			"shared": {Results: []goconfluence.Results{{
				Title: "shared.png",
				Links: &goconfluence.Links{Download: "/shared.png"},
			}}},
		},
		files: map[string][]byte{"/shared.png": []byte("image data")},
	}
	options := ExportOptions{OutputDir: t.TempDir()}
	crawler := newTestCrawler(source, options)
	if err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "root",
		mkDoc:     mkdocs.New("root", "root"),
	}); err != nil {
		t.Fatalf("crawlConfluence() error = %v", err)
	}

	output, err := os.ReadFile(filepath.Join(options.OutputDir, "docs", "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	markdown := string(output)
	for _, text := range []string{"Full page opening", "Full page ending"} {
		if strings.Count(markdown, text) != 1 {
			t.Errorf("%q occurs %d times in Markdown, want once:\n%s", text, strings.Count(markdown, text), markdown)
		}
	}
	if got := strings.Count(markdown, "Nested content"); got != 1 {
		t.Errorf("nested include occurs %d times in Markdown, want once:\n%s", got, markdown)
	}
	if got := strings.Count(markdown, "Reusable excerpt"); got != 2 {
		t.Errorf("excerpt content occurs %d times in Markdown, want twice:\n%s", got, markdown)
	}
	attachment, err := os.ReadFile(filepath.Join(options.OutputDir, "docs", "attachments", "shared.png"))
	if err != nil {
		t.Fatalf("included page attachment was not downloaded: %v", err)
	}
	if string(attachment) != "image data" {
		t.Errorf("included page attachment = %q, want image data", attachment)
	}
}

func TestExcerptIncludeRequiresExcerptMacro(t *testing.T) {
	page := &goconfluence.Content{
		ID:    "root",
		Title: "Root",
		Space: &goconfluence.Space{Key: "ROOT"},
		Body:  goconfluence.Body{Storage: goconfluence.Storage{Value: `<ac:structured-macro ac:name="excerpt-include"><ac:parameter ac:name="">LIB:Shared</ac:parameter></ac:structured-macro>`}},
	}
	source := &includeTestSource{
		pages: map[string]*goconfluence.Content{
			"root":   page,
			"shared": {ID: "shared", Title: "Shared", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>No excerpt here</p>"}}},
		},
		refs: map[string]string{"LIB\x00Shared": "shared"},
	}

	_, err := renderTestConfluencePage(context.Background(), page, "", confluenceplugin.NewResolver(source), "")
	if err == nil || !strings.Contains(err.Error(), "page has no excerpt macro") {
		t.Fatalf("expandPage() error = %v, want missing excerpt error", err)
	}
}

func TestIncludePageReferenceUsesSpaceKeyFromRiPage(t *testing.T) {
	macro := `<ac:structured-macro ac:name="excerpt-include"><ac:parameter ac:name=""><ac:link><ri:page ri:space-key="00010830B" ri:content-title="IP_303 : Transactional Outbox" /></ac:link></ac:parameter></ac:structured-macro>`

	page := &goconfluence.Content{ID: "root", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: macro}}}
	source := &includeTestSource{
		refs: map[string]string{"00010830B\x00IP_303 : Transactional Outbox": "target"},
		pages: map[string]*goconfluence.Content{
			"target": {ID: "target", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `<ac:structured-macro ac:name="excerpt"><ac:rich-text-body><p>Outbox excerpt</p></ac:rich-text-body></ac:structured-macro>`}}},
		},
	}
	result, err := renderTestConfluencePage(context.Background(), page, "", confluenceplugin.NewResolver(source), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(result.Markdown), "Outbox excerpt") {
		t.Errorf("resolved content = %q, want excerpt from the explicitly referenced space", result.Markdown)
	}
}

func TestIncludeExpansionRejectsCycles(t *testing.T) {
	page := &goconfluence.Content{
		ID:    "root",
		Title: "Root",
		Space: &goconfluence.Space{Key: "LIB"},
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
			<ac:structured-macro ac:name="include"><ac:parameter ac:name="">ri:page</ac:parameter><ri:page ri:content-id="root" ri:content-title="Root"/></ac:structured-macro>
		`}},
	}
	source := &includeTestSource{pages: map[string]*goconfluence.Content{"root": page}}

	_, err := renderTestConfluencePage(context.Background(), page, "", confluenceplugin.NewResolver(source), "")
	if err == nil || !strings.Contains(err.Error(), "include cycle detected") {
		t.Fatalf("expandPage() error = %v, want include cycle error", err)
	}
}
