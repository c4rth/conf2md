package exporter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/goconfluence"
)

type testSource struct {
	pages   map[string]*goconfluence.Content
	results []goconfluence.Results
	queries []goconfluence.SearchQuery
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
	end := min(start+query.Limit, len(s.results))
	return &goconfluence.Search{Results: s.results[start:end], TotalSize: len(s.results)}, nil
}

func testPage(id, space, content string) *goconfluence.Content {
	return &goconfluence.Content{
		ID: id, Title: id, Space: &goconfluence.Space{Key: space},
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: content}},
	}
}

func renderTestPage(source *testSource, page *goconfluence.Content) (string, []*goconfluence.Content, error) {
	result, err := renderTestConfluencePage(context.Background(), page, "", confluenceplugin.NewResolver(source), "")
	return string(result.Markdown), result.ReferencedPages, err
}

func TestMacroDispatcherRendersNestedMacrosAndSelfClosingSiblings(t *testing.T) {
	root := testPage("root", "ROOT", `
		<ac:structured-macro ac:name="panel"><ac:rich-text-body>
			<table><tr><td>
				<ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ri:page ri:content-id="shared"/></ac:parameter></ac:structured-macro>
			</td></tr></table>
			<ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ri:page ri:content-id="shared"/></ac:parameter></ac:structured-macro>
			<ac:structured-macro ac:name="detailssummary"><ac:parameter ac:name="cql">type = page</ac:parameter></ac:structured-macro>
		</ac:rich-text-body></ac:structured-macro>`)
	source := &testSource{pages: map[string]*goconfluence.Content{
		"shared": testPage("shared", "LIB", `<p>Shared content</p>`),
	}}
	content, referenced, err := renderTestPage(source, root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(content, "Shared content") != 2 || strings.Contains(content, `ac:name="include"`) || strings.Contains(content, `ac:name="detailssummary"`) {
		t.Errorf("unexpected resolved content: %s", content)
	}
	if !strings.Contains(content, `!!! quote "Quote"`) || len(referenced) != 1 || len(source.queries) != 1 {
		t.Errorf("wrapper, referenced pages or sibling report lost: %s; pages=%d; queries=%d", content, len(referenced), len(source.queries))
	}
}

func TestMacroDispatcherIgnoresMacroMarkupInCodeAndComments(t *testing.T) {
	root := testPage("root", "ROOT", `
		<!-- <ac:structured-macro ac:name="include"/> -->
		<ac:structured-macro ac:name="code"><ac:plain-text-body><![CDATA[<ac:structured-macro ac:name="include"/>]]></ac:plain-text-body></ac:structured-macro>
		<ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ri:page ri:content-id="shared"/></ac:parameter></ac:structured-macro>`)
	source := &testSource{pages: map[string]*goconfluence.Content{
		"shared": testPage("shared", "LIB", `<p>Shared content</p>`),
	}}
	content, referenced, err := renderTestPage(source, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(referenced) != 1 || !strings.Contains(content, `<ac:structured-macro`) || !strings.Contains(content, "Shared content") {
		t.Errorf("literal markup or real include lost: %s", content)
	}
}

func TestIncludedReportUsesIncludedPagesSpace(t *testing.T) {
	root := testPage("root", "ROOT", `<ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ri:page ri:content-id="shared"/></ac:parameter></ac:structured-macro>
		<ac:structured-macro ac:name="detailssummary"><ac:parameter ac:name="cql">space = currentSpace()</ac:parameter></ac:structured-macro>`)
	source := &testSource{pages: map[string]*goconfluence.Content{
		"shared": testPage("shared", "LIB", `<ac:structured-macro ac:name="detailssummary"><ac:parameter ac:name="cql">space = currentSpace()</ac:parameter></ac:structured-macro>`),
	}}
	_, _, err := renderTestPage(source, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(source.queries) != 2 || source.queries[0].CQLContext != `{"spaceKey":"LIB"}` || source.queries[1].CQLContext != `{"spaceKey":"ROOT"}` {
		t.Errorf("report contexts = %+v, want LIB inside include then ROOT for its sibling", source.queries)
	}
}

func TestMacroDispatcherSelectsFirstExcerptAndRendersItsChildren(t *testing.T) {
	root := testPage("root", "ROOT", `<ac:structured-macro ac:name="excerpt-include"><ac:parameter ac:name=""><ri:page ri:content-id="shared"/></ac:parameter></ac:structured-macro>`)
	source := &testSource{pages: map[string]*goconfluence.Content{
		"shared": testPage("shared", "LIB", `
				<p>Outside excerpt</p>
				<ac:structured-macro ac:name="excerpt"><ac:rich-text-body>
					<ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ri:page ri:content-id="nested"/></ac:parameter></ac:structured-macro>
				</ac:rich-text-body></ac:structured-macro>
				<ac:structured-macro ac:name="excerpt"><ac:rich-text-body><p>Second excerpt</p></ac:rich-text-body></ac:structured-macro>`),
		"nested": testPage("nested", "LIB", "<p>Nested excerpt content</p>"),
	}}
	content, referenced, err := renderTestPage(source, root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "Nested excerpt content") || strings.Contains(content, "Outside excerpt") || strings.Contains(content, "Second excerpt") || len(referenced) != 2 {
		t.Errorf("incorrect excerpt expansion: %s; referenced=%d", content, len(referenced))
	}
}

func TestMacroDispatcherPreservesPlainTextExcerpt(t *testing.T) {
	root := testPage("root", "ROOT", `<ac:structured-macro ac:name="excerpt-include"><ac:parameter ac:name=""><ri:page ri:content-id="shared"/></ac:parameter></ac:structured-macro>`)
	source := &testSource{pages: map[string]*goconfluence.Content{
		"shared": testPage("shared", "LIB", `<ac:structured-macro ac:name="excerpt"><ac:plain-text-body><![CDATA[x < y]]></ac:plain-text-body></ac:structured-macro>`),
	}}
	content, _, err := renderTestPage(source, root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "x &lt; y") {
		t.Errorf("plain-text excerpt lost: %s", content)
	}
}

func TestLocalRemoteMacrosRequireConfluenceConnection(t *testing.T) {
	for _, name := range []string{"include", "excerpt-include", "detailssummary"} {
		t.Run(name, func(t *testing.T) {
			content := fmt.Sprintf(`<ac:structured-macro ac:name="panel"><ac:rich-text-body><ac:structured-macro ac:name="%s"/></ac:rich-text-body></ac:structured-macro>`, name)
			markdown, err := convertConfluenceToMarkdown(content)
			if err == nil || !strings.Contains(err.Error(), "Confluence connection") || len(markdown) != 0 {
				t.Fatalf("local conversion = %q, %v; want no output and connection error", markdown, err)
			}
			markdown, err = convertConfluenceToMarkdown("<p>Independent conversion</p>")
			if err != nil || string(markdown) != "Independent conversion" {
				t.Fatalf("following conversion = %q, %v", markdown, err)
			}
		})
	}
}

func TestMacroDispatcherLimitsIncludeDepth(t *testing.T) {
	for _, depth := range []int{32, 33} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			source := &testSource{pages: make(map[string]*goconfluence.Content)}
			for i := range depth + 1 {
				body := "<p>Deep content</p>"
				if i < depth {
					body = fmt.Sprintf(`<ac:structured-macro ac:name="include"><ac:parameter ac:name=""><ri:page ri:content-id="%d"/></ac:parameter></ac:structured-macro>`, i+1)
				}
				source.pages[fmt.Sprint(i)] = testPage(fmt.Sprint(i), "ROOT", body)
			}
			content, _, err := renderTestPage(source, source.pages["0"])
			if depth == 32 {
				if err != nil || !strings.Contains(content, "Deep content") {
					t.Fatalf("maximum supported depth = %q, %v", content, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "maximum depth") || content != "" {
				t.Fatalf("excessive depth = %q, %v; want no output and depth error", content, err)
			}
		})
	}
}

func TestMacroDispatcherPropagatesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	page := testPage("root", "ROOT", `<ac:structured-macro ac:name="include"/>`)
	result, err := renderTestConfluencePage(ctx, page, "", nil, "")
	if !errors.Is(err, context.Canceled) || len(result.Markdown) != 0 {
		t.Fatalf("canceled conversion = %q, %v", result.Markdown, err)
	}
}

func TestMacroDispatcherRejectsRecursiveReports(t *testing.T) {
	report := `<ac:structured-macro ac:name="detailssummary"><ac:parameter ac:name="cql">type = page</ac:parameter></ac:structured-macro>`
	source := &testSource{
		pages: map[string]*goconfluence.Content{
			"properties": testPage("properties", "ROOT", `<ac:structured-macro ac:name="details"><ac:rich-text-body><table><tr><th>Report</th><td>`+report+`</td></tr></table></ac:rich-text-body></ac:structured-macro>`),
		},
		results: []goconfluence.Results{{ID: "properties"}},
	}
	source.results[0].Body = &source.pages["properties"].Body
	content, _, err := renderTestPage(source, testPage("root", "ROOT", report))
	if err == nil || !strings.Contains(err.Error(), "maximum depth") || content != "" {
		t.Fatalf("recursive report = %q, %v; want no output and depth error", content, err)
	}
}
