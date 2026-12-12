package confluenceplugin

import (
	"context"
	"fmt"
	"testing"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

type testSource struct {
	pages       map[string]*goconfluence.Content
	results     []goconfluence.Results
	queries     []goconfluence.SearchQuery
	searchLimit int
}

func (s *testSource) ResolvePageID(_ context.Context, space, title string) (string, error) {
	for id, page := range s.pages {
		if page.Title == title && page.Space != nil && page.Space.Key == space {
			return id, nil
		}
	}
	return "", fmt.Errorf("page %q not found in space %q", title, space)
}

func (s *testSource) GetPage(_ context.Context, id string, _ bool) (*goconfluence.Content, error) {
	if page := s.pages[id]; page != nil {
		return page, nil
	}
	return nil, fmt.Errorf("page %q not found", id)
}

func (s *testSource) Search(_ context.Context, query goconfluence.SearchQuery) (*goconfluence.Search, error) {
	s.queries = append(s.queries, query)
	start := min(query.Start, len(s.results))
	limit := query.Limit
	if s.searchLimit > 0 {
		limit = min(limit, s.searchLimit)
	}
	end := min(start+limit, len(s.results))
	return &goconfluence.Search{Results: s.results[start:end], Limit: limit, TotalSize: len(s.results)}, nil
}

func testPage(id, space, content string) *goconfluence.Content {
	return &goconfluence.Content{
		ID: id, Title: id, Space: &goconfluence.Space{Key: space},
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: content}},
	}
}

func TestMacroParametersDoNotReadNestedMacroParameters(t *testing.T) {
	doc, err := parseStorage(`<ac:structured-macro ac:name="details">
		<ac:parameter ac:name="id">outer</ac:parameter>
		<ac:rich-text-body><ac:structured-macro ac:name="details"><ac:parameter ac:name="id">inner</ac:parameter></ac:structured-macro></ac:rich-text-body>
	</ac:structured-macro>`)
	if err != nil {
		t.Fatal(err)
	}
	if got := macroParameters(doc.FirstChild)["id"]; got != "outer" {
		t.Errorf("outer macro id = %q, want outer", got)
	}
}
