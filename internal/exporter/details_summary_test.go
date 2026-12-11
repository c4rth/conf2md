package exporter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/c4rth/conf2md/internal/config"
	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/mkdocs"
)

func TestCrawlerRendersPagePropertiesReport(t *testing.T) {
	root := &goconfluence.Content{
		ID:    "root",
		Title: "Report",
		Space: &goconfluence.Space{Key: "DOCS"},
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
			<ac:structured-macro ac:name="detailssummary">
				<ac:parameter ac:name="cql">label = "report" AND space = currentSpace()</ac:parameter>
				<ac:parameter ac:name="id">report</ac:parameter>
				<ac:parameter ac:name="columns">Owner,Status</ac:parameter>
				<ac:parameter ac:name="sortBy">Status</ac:parameter>
				<ac:parameter ac:name="maxResults">2</ac:parameter>
			</ac:structured-macro>
		`}},
		Children: &goconfluence.Children{Page: &goconfluence.Search{}},
	}
	pageWithProperties := func(id, title, status, owner, macroID string) *goconfluence.Content {
		return &goconfluence.Content{
			ID:    id,
			Title: title,
			Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
				<ac:structured-macro ac:name="details">
					<ac:parameter ac:name="id">` + macroID + `</ac:parameter>
					<ac:rich-text-body><table><tbody>
						<tr><th>Status</th><td>` + status + `</td></tr>
						<tr><th>Owner</th><td><strong>` + owner + `</strong></td></tr>
					</tbody></table></ac:rich-text-body>
				</ac:structured-macro>
			`}},
		}
	}
	alpha := pageWithProperties("alpha", "Alpha Page", "Alpha", "Owner B", "report")
	beta := pageWithProperties("beta", "Beta Page", "Beta", "Owner C", "other")
	zulu := pageWithProperties("zulu", "Zulu Page", "Zulu", "Owner A", "report")
	source := &includeTestSource{
		pages: map[string]*goconfluence.Content{
			"root": root, "alpha": alpha, "beta": beta, "zulu": zulu,
		},
		search: &goconfluence.Search{Results: []goconfluence.Results{
			{ID: "zulu", Type: "page", Title: "Zulu Page", Body: &zulu.Body},
			{ID: "beta", Type: "page", Title: "Beta Page", Body: &beta.Body},
			{ID: "alpha", Type: "page", Title: "Alpha Page", Body: &alpha.Body},
		}},
	}
	output := &recordingOutputWriter{files: make(map[string][]byte), json: make(map[string]any)}
	options := ExportOptions{OutputDir: t.TempDir(), Markdown: config.MarkdownGFM}
	crawler := newCrawlerWithDependencies(source, markdownRenderer{resolver: confluenceplugin.NewResolver(source)}, output, options)

	if err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "root",
		mkDoc:     mkdocs.New("root", "root"),
	}); err != nil {
		t.Fatalf("crawlConfluence() error = %v", err)
	}
	markdown := string(output.files[filepath.Join(options.OutputDir, "docs", "index.md")])
	alphaIndex := strings.Index(markdown, "Alpha Page")
	zuluIndex := strings.Index(markdown, "Zulu Page")
	if alphaIndex < 0 || zuluIndex < 0 || alphaIndex > zuluIndex {
		t.Fatalf("report pages were not sorted by Status:\n%s", markdown)
	}
	for _, expected := range []string{"Owner B", "Owner A", "Status", "Owner"} {
		if !strings.Contains(markdown, expected) {
			t.Errorf("report Markdown does not contain %q:\n%s", expected, markdown)
		}
	}
	if strings.Contains(markdown, "Owner C") || strings.Contains(markdown, "Beta Page") {
		t.Errorf("report included a page without the requested Page Properties ID:\n%s", markdown)
	}
	if len(source.searchCalls) != 1 || source.searchCalls[0].CQL != `label = "report" AND space = currentSpace()` || source.searchCalls[0].CQLContext != `{"spaceKey":"DOCS"}` || source.searchCalls[0].Start != 0 {
		t.Errorf("search calls = %+v, want one CQL search from the first result", source.searchCalls)
	}
	if len(source.pageCalls) != 1 || source.pageCalls[0] != "root" {
		t.Errorf("page fetches = %v, want only the report page", source.pageCalls)
	}
}

func TestDetailsSummaryFetchesBodiesOnlyThroughSearch(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/content/search" || r.URL.Query().Get("expand") != "body.storage" {
			t.Errorf("unexpected report request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(goconfluence.Search{
			Results: []goconfluence.Results{{
				ID: "result", Type: "page", Title: "Result page",
				Body: &goconfluence.Body{Storage: goconfluence.Storage{Value: `
					<ac:structured-macro ac:name="details"><ac:rich-text-body><table>
					<tr><th>Status</th><td>Ready</td></tr>
					</table></ac:rich-text-body></ac:structured-macro>`}},
			}},
			TotalSize: 1,
		})
	}))
	defer server.Close()
	source := newTestConfluenceSource(t, server)
	root := testPage("root", "DOCS", `<ac:structured-macro ac:name="detailssummary">
		<ac:parameter ac:name="cql">type = page</ac:parameter></ac:structured-macro>`)
	result, err := renderTestConfluencePage(t.Context(), root, config.MarkdownGFM,
		confluenceplugin.NewResolver(source), "")
	if err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Errorf("report issued %d HTTP requests, want one search", requests)
	}
	if !strings.Contains(string(result.Markdown), "Result page") || !strings.Contains(string(result.Markdown), "Ready") {
		t.Errorf("missing expanded report values:\n%s", result.Markdown)
	}
	if len(result.ReferencedPages) != 1 || result.ReferencedPages[0].ID != "result" {
		t.Errorf("referenced report pages = %+v", result.ReferencedPages)
	}
}

func TestDetailsSummaryUsesConfiguredHeadings(t *testing.T) {
	root := &goconfluence.Content{ID: "root", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
		<ac:structured-macro ac:name="detailssummary">
			<ac:parameter ac:name="firstcolumn">Pattern</ac:parameter>
			<ac:parameter ac:name="headings">Status,Category,Summary</ac:parameter>
			<ac:parameter ac:name="cql">label in (&quot;pattern&quot;,&quot;ip&quot;)</ac:parameter>
		</ac:structured-macro>`}}}
	source := &includeTestSource{
		search: &goconfluence.Search{Results: []goconfluence.Results{{ID: "pattern", Type: "page"}}},
		pages: map[string]*goconfluence.Content{
			"pattern": {ID: "pattern", Title: "Example Pattern", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
				<ac:structured-macro ac:name="details"><ac:rich-text-body><table>
					<tr><th>Summary</th><td>Short summary</td></tr>
					<tr><th>Category</th><td>Integration</td></tr>
					<tr><th>Status</th><td>Active</td></tr>
					<tr><th>Description</th><td>Excluded description</td></tr>
				</table></ac:rich-text-body></ac:structured-macro>`}}},
		},
	}
	source.search.Results[0].Body = &source.pages["pattern"].Body
	source.search.Results[0].Title = source.pages["pattern"].Title
	result, err := renderTestConfluencePage(context.Background(), root, config.MarkdownGFM, confluenceplugin.NewResolver(source), "")
	if err != nil {
		t.Fatal(err)
	}
	markdown := result.Markdown
	lines := strings.Split(strings.TrimSpace(string(markdown)), "\n")
	if lines[0] != "| Pattern | Status | Category | Summary |" {
		t.Errorf("report header = %q, want configured headings in order", lines[0])
	}
	if strings.Contains(string(markdown), "Description") || strings.Contains(string(markdown), "Excluded description") {
		t.Errorf("report includes an unselected property:\n%s", markdown)
	}
}
