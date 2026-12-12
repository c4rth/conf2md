package confluenceplugin

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

func TestDetailsSummaryRequiresConnection(t *testing.T) {
	for _, tt := range []struct {
		name     string
		resolver *Resolver
	}{
		{"no resolver", nil},
		{"resolver without source", NewResolver(nil)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plugin := New(gfmFlavor(t), WithRemoteMacros(tt.resolver, nil, ""))
			conv := converter.NewConverter(converter.WithPlugins(plugin))
			if _, err := conv.ConvertString(`<ac:structured-macro ac:name="detailssummary"></ac:structured-macro>`); err != nil {
				t.Fatal(err)
			}
			if err := plugin.Err(); !errors.Is(err, errDetailsSummaryRequiresConnection) {
				t.Errorf("plugin.Err() = %v, want the missing-connection sentinel", err)
			}
		})
	}
}

func TestSplitReportColumnsSupportsQuotedCommas(t *testing.T) {
	got := splitReportColumns(`Status, "My ""new"" column, yes", Owner`)
	want := []string{"Status", `My "new" column, yes`, "Owner"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitReportColumns() = %#v, want %#v", got, want)
	}
}

func TestDetailssummarySearchPaginatesUntilReportIsFull(t *testing.T) {
	pages := make(map[string]*goconfluence.Content)
	results := make([]goconfluence.Results, 102)
	for i := range 100 {
		id := fmt.Sprintf("without-properties-%03d", i)
		results[i] = goconfluence.Results{ID: id, Type: "page", Title: id}
		pages[id] = testPage(id, "", "<p>No Page Properties macro</p>")
		results[i].Body = &pages[id].Body
	}
	for i, title := range []string{"First", "Second"} {
		id := fmt.Sprintf("report-page-%d", i)
		results[100+i] = goconfluence.Results{ID: id, Type: "page", Title: title}
		pages[id] = testPage(id, "", `
			<ac:structured-macro ac:name="details"><ac:rich-text-body><table>
				<tr><th>Status</th><td>`+title+`</td></tr>
			</table></ac:rich-text-body></ac:structured-macro>`)
		results[100+i].Body = &pages[id].Body
	}
	source := &testSource{results: results}
	options := detailSummaryOptions{cql: "type = page", titleColumn: "Title", sortBy: "Status", maxResults: 2}
	rows, _, err := NewResolver(source).reportRows(context.Background(), options, "CTX")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(source.queries) != 2 || source.queries[0].Start != 0 || source.queries[1].Start != 100 {
		t.Fatalf("report rows = %d, search calls = %+v; want two rows from two pages", len(rows), source.queries)
	}
	for _, query := range source.queries {
		if query.CQLContext != `{"spaceKey":"CTX"}` {
			t.Errorf("CQL context = %q, want current-space context", query.CQLContext)
		}
		if !reflect.DeepEqual(query.Expand, []string{"body.storage"}) {
			t.Errorf("search expand = %v, want body.storage", query.Expand)
		}
	}
}

func TestReportRowsHandlesServerCappedExpandedBatches(t *testing.T) {
	empty := &goconfluence.Body{}
	properties := &goconfluence.Body{Storage: goconfluence.Storage{Value: `
		<ac:structured-macro ac:name="details"><ac:rich-text-body><table>
		<tr><th>Status</th><td>Ready</td></tr>
		</table></ac:rich-text-body></ac:structured-macro>`}}
	source := &testSource{searchLimit: 2, results: []goconfluence.Results{
		{ID: "empty-1", Body: empty},
		{ID: "empty-2", Body: empty},
		{ID: "first", Title: "First", Body: properties},
		{ID: "second", Title: "Second", Body: properties},
		{ID: "unused", Body: properties},
	}}
	rows, pages, err := NewResolver(source).reportRows(t.Context(), detailSummaryOptions{
		cql: "type = page", maxResults: 2,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(pages) != 2 || pages[0].ID != "first" || pages[1].ID != "second" {
		t.Fatalf("report returned %d rows and pages %+v, want first and second", len(rows), pages)
	}
	if len(source.queries) != 2 || source.queries[1].Start != 2 {
		t.Errorf("search queries = %+v, want two batches at offsets 0 and 2", source.queries)
	}
}

func TestReportRowsRejectsMissingExpandedBody(t *testing.T) {
	source := &testSource{results: []goconfluence.Results{{ID: "page", Title: "Missing body"}}}
	_, _, err := NewResolver(source).reportRows(t.Context(), detailSummaryOptions{
		cql: "type = page", maxResults: 1,
	}, "")
	if err == nil || !strings.Contains(err.Error(), "no expanded storage body") {
		t.Fatalf("report error = %v, want a missing expanded-body error", err)
	}
}

func TestParseDetailsSummaryOptionsValidatesRequiredValues(t *testing.T) {
	for _, markup := range []string{
		`<ac:structured-macro ac:name="detailssummary"/>`,
		`<ac:structured-macro ac:name="detailssummary"><ac:parameter ac:name="cql">type = page</ac:parameter><ac:parameter ac:name="maxResults">3001</ac:parameter></ac:structured-macro>`,
	} {
		doc, err := parseStorage(markup)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseDetailsSummaryOptions(doc.FirstChild); err == nil {
			t.Errorf("accepted invalid report: %s", markup)
		}
	}
	doc, err := parseStorage(`<ac:structured-macro ac:name="detailssummary"><ac:parameter ac:name="cql">label = "report"</ac:parameter></ac:structured-macro>`)
	if err != nil {
		t.Fatal(err)
	}
	options, err := parseDetailsSummaryOptions(doc.FirstChild)
	if err != nil {
		t.Fatal(err)
	}
	if got := detailsSummaryCQL(options); got != `label = "report" ORDER BY lastmodified DESC` {
		t.Errorf("default report CQL = %q, want modified-date sorting", got)
	}
}
