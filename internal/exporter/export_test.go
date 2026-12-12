package exporter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/flavor"
	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/mkdocs"
)

func TestConvertConfluenceToMarkdownBytes(t *testing.T) {
	got, err := convertConfluenceToMarkdown("<p>Hello <strong>world</strong>.</p>")
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte("Hello **world**."); !bytes.Equal(got, want) {
		t.Errorf("Markdown = %q, want %q", got, want)
	}
}

func TestConvertContentPropagatesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := convertContent(ctx, "<p>content</p>", flavor.MarkdownGFM, zerolog.Nop())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("convertContent() error = %v, want context.Canceled", err)
	}
}

func TestConvertToMarkdownRejectsUnknownFlavorBeforeRemovingOutput(t *testing.T) {
	output := &recordingOutputWriter{files: map[string][]byte{}, json: map[string]any{}}
	options := ExportOptions{Page: "page.html", OutputDir: t.TempDir(), Markdown: "html", Local: true}

	err := convertToMarkdown(t.Context(), options, nil, output)
	if err == nil || !strings.Contains(err.Error(), `"html"`) {
		t.Fatalf("convertToMarkdown() error = %v, want the unknown flavor", err)
	}
	if len(output.removed) != 0 || len(output.files) != 0 {
		t.Errorf("removed %v and wrote %d files before rejecting the flavor", output.removed, len(output.files))
	}
}

func TestConvertLocalMarkdownExport(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(inputPath, []byte("<p>Hello <strong>world</strong>.</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	outputDir := t.TempDir()
	options := ExportOptions{
		Page:      inputPath,
		OutputDir: outputDir,
		Markdown:  flavor.MarkdownGFM,
		Local:     true,
	}

	if err := ConvertConfluenceToMarkdown(context.Background(), options, nil); err != nil {
		t.Fatalf("ConvertConfluenceToMarkdown() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(outputDir, "docs", "index.md"))
	if err != nil {
		t.Fatalf("read exported Markdown: %v", err)
	}
	if want := "Hello **world**."; string(got) != want {
		t.Errorf("exported Markdown = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "mkdocs.yml")); err != nil {
		t.Fatalf("read generated MkDocs config: %v", err)
	}
}

func TestConvertConfluenceToMarkdownKeepsLinksAfterSelfClosingTags(t *testing.T) {
	input := `<p><ac:link><ri:page ri:content-title="First" />
<ac:plain-text-link-body><![CDATA[  First link ]]></ac:plain-text-link-body></ac:link>
<ac:emoticon ac:name="x" /> <ac:link><ri:page ri:content-title="Second" />
<ac:plain-text-link-body><![CDATA[Second link ?]]></ac:plain-text-link-body></ac:link></p>`
	got, err := convertConfluenceToMarkdown(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[First link](first)", "[Second link ?](second)"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("Markdown = %q, want it to contain %q", got, want)
		}
	}
}

func TestConvertConfluenceSectionColumnsToMarkdownTable(t *testing.T) {
	input := `<ac:structured-macro ac:name="section"><ac:rich-text-body>
		<ac:structured-macro ac:name="column"><ac:rich-text-body><p>First | column</p></ac:rich-text-body></ac:structured-macro>
		<ac:structured-macro ac:name="column"><ac:rich-text-body><p>Second</p></ac:rich-text-body></ac:structured-macro>
	</ac:rich-text-body></ac:structured-macro>`

	got, err := convertConfluenceToMarkdown(input)
	if err != nil {
		t.Fatal(err)
	}
	if want := "|  |  |\n| --- | --- |\n| First \\| column | Second |"; string(got) != want {
		t.Errorf("Markdown = %q, want %q", got, want)
	}
}

func TestConvertConfluenceSectionWithoutColumns(t *testing.T) {
	got, err := convertConfluenceToMarkdown(`<ac:structured-macro ac:name="section"><ac:rich-text-body><p>Content</p></ac:rich-text-body></ac:structured-macro>`)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Content"; string(got) != want {
		t.Errorf("Markdown = %q, want %q", got, want)
	}
}

func TestConvertConfluenceToMarkdownEscapesLeadingHash(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{"paragraph", "<p>#heading</p>", `\#heading`},
		{"ordered list item", "<ol><li>#1 sample</li></ol>", "1. \\#1 sample\n"},
		{"unordered list item", "<ul><li>#tag</li></ul>", "- \\#tag\n"},
		{"heading content", "<h1>#title</h1>", "# \\#title"},
		{"inline hash", "<p>text #tag</p>", "text #tag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertConfluenceToMarkdown(tt.html)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("Markdown = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertConfluenceToMarkdownPreservesUnderlineWithBold(t *testing.T) {
	got, err := convertConfluenceToMarkdown("<u><strong>right click</strong></u>")
	if err != nil {
		t.Fatal(err)
	}
	if want := "<ins>**right click**</ins>"; string(got) != want {
		t.Errorf("Markdown = %q, want %q", got, want)
	}
}

func TestConvertConfluenceToMarkdownListEndsWithNewline(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{"ordered", "<ol><li>first</li><li>second</li></ol>", "1. first\n2. second\n"},
		{"unordered", "<ul><li>first</li><li>second</li></ul>", "- first\n- second\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertConfluenceToMarkdown(tt.html)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("Markdown = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertConfluenceToMarkdownOrderedListNumbering(t *testing.T) {
	tests := []struct {
		name string
		html string
		want string
	}{
		{"start attribute", `<ol start="4"><li>first</li><li>second</li></ol>`, "4. first\n5. second\n"},
		{"item value", `<ol><li>first</li><li value="7">second</li><li>third</li></ol>`, "1. first\n7. second\n8. third\n"},
		{"reversed", `<ol reversed><li>first</li><li>second</li></ol>`, "2. first\n1. second\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertConfluenceToMarkdown(tt.html)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("Markdown = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertConfluenceToMarkdownAddsNewlineAfterEachList(t *testing.T) {
	got, err := convertConfluenceToMarkdown("<ul><li>outer<ul><li>inner</li></ul>after inner list</li></ul>after outer list<ol><li>last</li></ol>after ordered list")
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{"after inner list", "after outer list", "after ordered list"} {
		index := strings.Index(string(got), text)
		if index == -1 {
			t.Fatalf("Markdown %q does not contain %q", got, text)
		}
		prefix := bytes.TrimRight(got[:index], " \t")
		newlineCount := 0
		for i := len(prefix) - 1; i >= 0 && prefix[i] == '\n'; i-- {
			newlineCount++
		}
		if newlineCount != 2 {
			t.Errorf("Markdown has %d newlines before %q, want 2: %q", newlineCount, text, got)
		}
	}
}

func TestConvertConfluenceToMarkdownDoesNotAddNewlineAfterFollowingParagraph(t *testing.T) {
	got, err := convertConfluenceToMarkdown("<ul><li>item</li></ul><p>After</p>")
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(string(got), "\n") {
		t.Errorf("Markdown = %q, should not have a final newline after a paragraph", got)
	}
}

func TestConvertConfluenceToMarkdownKeepsListTableRowsOnOneLine(t *testing.T) {
	got, err := convertConfluenceToMarkdown("<table><tr><th>Actions</th></tr><tr><td><ul><li>First</li><li>Second</li></ul></td></tr></table>")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "- First<br />- Second |") {
		t.Errorf("list table cell was not kept on one Markdown row: %q", got)
	}
}

func TestUniqueChildPageNames(t *testing.T) {
	children := []goconfluence.Results{
		{ID: "10", Title: "A Page"},
		{ID: "11", Title: "a-page"},
		{ID: "12", Title: "Unique"},
		{ID: "13", Title: "!!!"},
		{ID: "14", Title: "???"},
	}
	want := []string{"a-page-10", "a-page-11", "unique", "untitled-13", "untitled-14"}

	if got := uniqueChildPageNames(children); !reflect.DeepEqual(got, want) {
		t.Errorf("uniqueChildPageNames() = %v, want %v", got, want)
	}
}

func TestPageOutputLocationUsesNestedDirectory(t *testing.T) {
	content := &goconfluence.Content{Title: "Child Group"}
	children := &goconfluence.Search{Results: []goconfluence.Results{{ID: "20"}}}

	tests := []struct {
		name     string
		level    int
		children *goconfluence.Search
		pageName string
		wantDir  string
		wantFile string
	}{
		{"root", 0, children, "", "docs/parent", "index"},
		{"nested index", 2, children, "child-group", "docs/parent/child-group", "index"},
		{"nested leaf", 2, &goconfluence.Search{}, "child-20", "docs/parent", "child-20"},
		{"title fallback", 2, children, "", "docs/parent/child-group", "index"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, filename := pageOutputLocation(content, tt.children, tt.level, filepath.FromSlash("docs/parent"), tt.pageName)
			if dir != filepath.FromSlash(tt.wantDir) || filename != tt.wantFile {
				t.Errorf("pageOutputLocation() = (%q, %q), want (%q, %q)", dir, filename, tt.wantDir, tt.wantFile)
			}
		})
	}
}

func TestConvertAndWritePageKeepsNestedMkDocsPath(t *testing.T) {
	options := ExportOptions{OutputDir: t.TempDir()}
	content := &goconfluence.Content{Title: "Child", Body: goconfluence.Body{
		Storage: goconfluence.Storage{Value: "<p>content</p>"},
	}}

	root := mkdocs.New("root", "root")
	page, _, err := newTestCrawler(nil, options).pages.convertAndWritePage(context.Background(), content, "docs/parent/child", "index", root)
	if err != nil {
		t.Fatalf("convertAndWritePage() error = %v", err)
	}

	if got, want := page.Path, "parent/child/index.md"; got != want {
		t.Errorf("MkDocs page path = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(options.OutputDir, "docs", filepath.FromSlash(page.Path))); err != nil {
		t.Fatalf("generated page does not exist at its navigation path: %v", err)
	}
	navigation, err := root.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(navigation, "'Child': parent/child/index.md") {
		t.Errorf("generated MkDocs navigation lost nested path: %s", navigation)
	}
}

func TestCrawlConfluencePreservesParentAndChildMarkdown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var response any
		switch r.URL.Path {
		case "/content/parent":
			response = goconfluence.Content{ID: "parent", Title: "Parent", Body: goconfluence.Body{
				Storage: goconfluence.Storage{Value: "<p>Parent content</p>"},
			}, Children: &goconfluence.Children{Page: &goconfluence.Search{
				Results: []goconfluence.Results{{ID: "child", Title: "Child"}},
			}}}
		case "/content/child":
			response = goconfluence.Content{ID: "child", Title: "Child", Body: goconfluence.Body{
				Storage: goconfluence.Storage{Value: "<p>Child content</p>"},
			}, Children: &goconfluence.Children{Page: &goconfluence.Search{}}}
		case "/content/parent/child/page":
			response = goconfluence.Search{Results: []goconfluence.Results{{ID: "child", Title: "Child"}}}
		case "/content/child/child/page", "/content/parent/child/attachment", "/content/child/child/attachment":
			response = goconfluence.Search{}
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()
	source := newTestConfluenceSource(t, server)
	options := ExportOptions{OutputDir: t.TempDir(), ExportChildren: true}
	root := mkdocs.New("root", "root")
	crawler := newTestCrawler(source, options)
	var logs bytes.Buffer
	crawler.logger = zerolog.New(&logs).With().Str("component", "crawler").Logger()
	if err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "parent",
		mkDoc:     root,
	}); err != nil {
		t.Fatal(err)
	}
	type pageEvent struct {
		Message, Component, Title string
		PageID                    string `json:"page_id"`
		Depth                     int
	}
	var converted []pageEvent
	for line := range bytes.Lines(logs.Bytes()) {
		var event pageEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		if event.Message == "converting page" {
			converted = append(converted, event)
		}
	}
	wantEvents := []pageEvent{
		{"converting page", "crawler", "Parent", "parent", 0},
		{"converting page", "crawler", "Child", "child", 1},
	}
	if !reflect.DeepEqual(converted, wantEvents) {
		t.Errorf("page conversion events = %+v, want %+v", converted, wantEvents)
	}
	for path, want := range map[string]string{
		"docs/index.md": "Parent content",
		"docs/child.md": "Child content",
	} {
		got, err := os.ReadFile(filepath.Join(options.OutputDir, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if len(root.Children) != 1 || len(root.Children[0].Children) != 1 {
		t.Fatalf("unexpected exported navigation tree: %+v", root)
	}
}

func TestCrawlConfluencePreservesConfluenceChildPageOrderInMkDocs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var response any
		switch r.URL.Path {
		case "/content/parent":
			// API returns children out of sidebar order (e.g. creation/ID order).
			response = goconfluence.Content{
				ID:    "parent",
				Title: "Parent",
				Body:  goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>Parent</p>"}},
				Children: &goconfluence.Children{Page: &goconfluence.Search{
					Limit: 25,
					Results: []goconfluence.Results{
						{ID: "3", Title: "Third Step", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`300`)}},
						{ID: "1", Title: "First Step", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`100`)}},
						{ID: "2", Title: "Second Step", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`200`)}},
					},
				}},
			}
		case "/content/1", "/content/2", "/content/3":
			id := strings.TrimPrefix(r.URL.Path, "/content/")
			response = goconfluence.Content{
				ID:       id,
				Title:    "Page " + id,
				Body:     goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>" + id + "</p>"}},
				Children: &goconfluence.Children{Page: &goconfluence.Search{}},
			}
		case "/content/parent/child/attachment",
			"/content/1/child/attachment",
			"/content/2/child/attachment",
			"/content/3/child/attachment":
			response = goconfluence.Search{}
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	source := newTestConfluenceSource(t, server)
	options := ExportOptions{OutputDir: t.TempDir(), ExportChildren: true}
	root := mkdocs.New("root", "root")
	if err := newTestCrawler(source, options).crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "parent",
		mkDoc:     root,
	}); err != nil {
		t.Fatal(err)
	}

	got := make([]string, len(root.Children[0].Children))
	for i, child := range root.Children[0].Children {
		got[i] = child.Path
	}
	want := []string{"first-step.md", "second-step.md", "third-step.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MkDocs child order = %v, want %v", got, want)
	}
}

func TestDownloadAttachmentsFetchesReferencedGliffyFromOtherPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var response any
		switch r.URL.Path {
		case "/content/current/child/attachment":
			response = goconfluence.Search{Results: []goconfluence.Results{{
				Title: "local.txt",
				Links: &goconfluence.Links{Download: "/download/local.txt"},
			}}}
		case "/content/remote/child/attachment":
			response = goconfluence.Search{Results: []goconfluence.Results{
				{Title: "diagram.gliffy", Links: &goconfluence.Links{Download: "/download/diagram.gliffy"}},
				{Title: "unreferenced.txt", Links: &goconfluence.Links{Download: "/download/unreferenced.txt"}},
			}}
		case "/download/local.txt":
			_, _ = w.Write([]byte("local attachment"))
			return
		case "/download/diagram.gliffy":
			_, _ = w.Write([]byte("referenced Gliffy attachment"))
			return
		case "/download/unreferenced.txt":
			t.Error("downloaded an unreferenced attachment from another page")
			http.NotFound(w, r)
			return
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	source := newTestConfluenceSource(t, server)
	options := ExportOptions{OutputDir: t.TempDir()}
	page := &goconfluence.Content{
		ID:    "current",
		Title: "Current",
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `
			<ac:structured-macro ac:name="gliffy">
				<ac:parameter ac:name="pageid">remote</ac:parameter>
				<ac:parameter ac:name="name">diagram.gliffy</ac:parameter>
			</ac:structured-macro>
			<ac:structured-macro ac:name="gliffy">
				<ac:parameter ac:name="pageid">current</ac:parameter>
				<ac:parameter ac:name="name">same-page.gliffy</ac:parameter>
			</ac:structured-macro>
			<ac:structured-macro ac:name="other">
				<ac:parameter ac:name="pageid">ignored</ac:parameter>
				<ac:parameter ac:name="name">ignored.gliffy</ac:parameter>
			</ac:structured-macro>
		`}},
	}

	doc, err := confluenceplugin.ParseStorage(page.Body.Storage.Value)
	if err != nil {
		t.Fatal(err)
	}
	references := confluenceplugin.GliffyReferences(doc, page.ID)
	if err := newTestCrawler(source, options).attachments.downloadAttachments(context.Background(), "docs", page, references); err != nil {
		t.Fatalf("downloadAttachments() error = %v", err)
	}

	for path, want := range map[string]string{
		"docs/attachments/local.txt":      "local attachment",
		"docs/attachments/diagram.gliffy": "referenced Gliffy attachment",
	} {
		got, err := os.ReadFile(filepath.Join(options.OutputDir, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("read downloaded attachment %q: %v", path, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

func TestCrawlConfluenceStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/content/parent":
			cancel()
			_ = json.NewEncoder(w).Encode(goconfluence.Content{ID: "parent", Title: "Parent",
				Children: &goconfluence.Children{Page: &goconfluence.Search{
					Results: []goconfluence.Results{{ID: "child", Title: "Child"}},
				}}})
		default:
			t.Errorf("unexpected request after cancellation: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	source := newTestConfluenceSource(t, server)
	options := ExportOptions{OutputDir: t.TempDir(), ExportChildren: true}
	err := newTestCrawler(source, options).crawlConfluence(ctx, pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "parent",
		mkDoc:     mkdocs.New("root", "root"),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("crawlConfluence() error = %v, want context.Canceled", err)
	}
}

func TestCrawlConfluenceWritesDebugPageJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var response any
		switch r.URL.Path {
		case "/content/page-123":
			response = goconfluence.Content{
				ID:       "page-123",
				Title:    "Debug page",
				Body:     goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>Body</p>"}},
				Children: &goconfluence.Children{Page: &goconfluence.Search{}},
			}
		case "/content/page-123/child/attachment":
			response = goconfluence.Search{}
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	source := newTestConfluenceSource(t, server)
	options := ExportOptions{OutputDir: t.TempDir(), DumpJSON: true}
	crawler := newTestCrawler(source, options)
	if err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "page-123",
		mkDoc:     mkdocs.New("root", "root"),
	}); err != nil {
		t.Fatalf("crawlConfluence() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(options.OutputDir, "json", "page-123.json"))
	if err != nil {
		t.Fatalf("read debug JSON: %v", err)
	}
	var got goconfluence.Content
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal debug JSON: %v", err)
	}
	if got.ID != "page-123" || got.Body.Storage.Value != "<p>Body</p>" {
		t.Errorf("debug JSON content = (%q, %q), want (%q, %q)", got.ID, got.Body.Storage.Value, "page-123", "<p>Body</p>")
	}
}

func TestSanitizeConfluenceHTMLRemovesEmptyParagraphs(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "<p>a</p><p></p><p>b</p>", "<p>a</p><p>b</p>"},
		{"whitespace only", "<p>a</p><p> \n\t</p>", "<p>a</p>"},
		{"self-closing", "<p/><p />x", "x"},
		{"attributes", `<p class="auto-cursor-target"></p><P style="x" />y`, "y"},
		{"keeps content", "<p> a </p><p><br/></p><p>&nbsp;</p>", "<p> a </p><p><br/></p><p>&nbsp;</p>"},
		{"keeps other tags", "<pre></pre><param/><progress></progress>", "<pre></pre><param/><progress></progress>"},
		{
			"keeps code block content",
			"<p></p><ac:plain-text-body><![CDATA[<p></p>]]></ac:plain-text-body>",
			"<pre><code>&lt;p&gt;&lt;/p&gt;</code></pre>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := confluenceplugin.NormalizeHTML(tt.input); got != tt.want {
				t.Errorf("sanitizeConfluenceHTML(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestConvertConfluenceToMarkdownTextFormatting(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"<p><u>x</u></p>", "<ins>x</ins>"},
		{"<p><sub>x</sub></p>", "~x~"},
		{"<p><sup>x</sup></p>", "^x^"},
		{"<p><strong>x</strong></p>", "**x**"},
		{"<p><b>x</b></p>", "**x**"},
		{"<p><em>x</em></p>", "_x_"},
		{"<p><i>x</i></p>", "_x_"},
		{"<p><s>x</s></p>", "~~x~~"},
		{"<p><del>x</del></p>", "~~x~~"},
		{"<pre>x</pre>", "`x`"},
		{"<pre><code>x</code></pre>", "x"},
		{"<p><strong><em>x</em></strong></p>", "**_x_**"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := convertConfluenceToMarkdown(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("convertConfluenceToMarkdown(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestConvertConfluenceToMarkdownGFM(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"alert", `<ac:structured-macro ac:name="warning"><ac:rich-text-body><p>Careful</p></ac:rich-text-body></ac:structured-macro>`, "> [!WARNING]\n> Careful"},
		{"alert title", `<ac:structured-macro ac:name="info"><ac:parameter ac:name="title">Heads up</ac:parameter><ac:rich-text-body><p>Body</p></ac:rich-text-body></ac:structured-macro>`, "> [!NOTE]\n> **Heads up**\n>\n> Body"},
		{"noformat", `<ac:structured-macro ac:name="noformat"><ac:plain-text-body><![CDATA[plain text]]></ac:plain-text-body></ac:structured-macro>`, "```\nplain text\n```"},
		{"expand", `<ac:structured-macro ac:name="expand"><ac:parameter ac:name="title">More</ac:parameter><ac:rich-text-body><p>Hidden</p></ac:rich-text-body></ac:structured-macro>`, "<details>\n<summary>More</summary>\n\nHidden\n\n</details>"},
		{"panel", `<ac:structured-macro ac:name="panel"><ac:rich-text-body><p>Quoted</p></ac:rich-text-body></ac:structured-macro>`, "> Quoted"},
		{"tab", `<ac:structured-macro ac:name="tab-pane"><ac:parameter ac:name="name">First</ac:parameter><ac:rich-text-body><p>Content</p></ac:rich-text-body></ac:structured-macro>`, "**First**\n\nContent"},
		{"sub", "<p>H<sub>2</sub>O</p>", "H<sub>2</sub>O"},
		{"sup", "<p>x<sup>2</sup></p>", "x<sup>2</sup>"},
		{"highlight", `<p><span style="background-color: yellow;">x</span></p>`, "<mark>x</mark>"},
		{"image size", `<ac:image ac:width="100"><ri:attachment ri:filename="a.png"/></ac:image>`, `<img src="attachments/a.png" alt="" width="100">`},
		{"external image", `<ac:image ac:alt="Logo"><ri:url ri:value="https://example.com/logo.png"/></ac:image>`, `![Logo](https://example.com/logo.png)`},
		{"page link anchor", `<ac:link ac:anchor="My Section"><ri:page ri:content-title="Target"/><ac:plain-text-link-body><![CDATA[Jump]]></ac:plain-text-link-body></ac:link>`, `[Jump](target#My-Section)`},
		{"rich link body", `<ac:link><ri:page ri:content-title="Target"/><ac:link-body>Read <strong>this</strong></ac:link-body></ac:link>`, `[Read **this**](target)`},
		{"attachment link label", `<ac:link><ri:attachment ri:filename="report.pdf"/><ac:plain-text-link-body><![CDATA[Download report]]></ac:plain-text-link-body></ac:link>`, `[Download report](attachments/report.pdf)`},
		{"attachment link default", `<ac:link><ri:attachment ri:filename="report.pdf"/></ac:link>`, `[report.pdf](attachments/report.pdf)`},
		{"classic emoticon", `<p>Hi <ac:emoticon ac:name="tick"/> done</p>`, `Hi ✅ done`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := convertTestContentFlavor(tt.input, "gfm")
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(got)) != tt.want {
				t.Errorf("gfm conversion of %q = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

type recordingMarkdownRenderer struct {
	content string
	flavor  string
}

func (r *recordingMarkdownRenderer) Render(_ context.Context, page *goconfluence.Content, flavor string) (RenderResult, error) {
	r.content = page.Body.Storage.Value
	r.flavor = flavor
	return RenderResult{Markdown: []byte("rendered")}, nil
}

type recordingOutputWriter struct {
	files   map[string][]byte
	json    map[string]any
	fail    map[string]error
	removed []string
}

func (w *recordingOutputWriter) WriteFile(path string, data []byte) error {
	if err := w.fail[path]; err != nil {
		return err
	}
	w.files[path] = append([]byte(nil), data...)
	return nil
}

func (w *recordingOutputWriter) WriteJSONFile(path string, value any) error {
	w.json[path] = value
	return nil
}

func (w *recordingOutputWriter) WriteFileStream(path string, write func(io.Writer) error) error {
	var data bytes.Buffer
	if err := write(&data); err != nil {
		return err
	}
	return w.WriteFile(path, data.Bytes())
}

func (w *recordingOutputWriter) RemoveDir(basePath, dirName string) error {
	w.removed = append(w.removed, filepath.Join(basePath, dirName))
	return nil
}

type recordingPageSource struct {
	page              *goconfluence.Content
	pages             map[string]*goconfluence.Content
	resolvedSpace     string
	resolvedTitle     string
	search            *goconfluence.Search
	searchQueries     []goconfluence.SearchQuery
	attachments       map[string]*goconfluence.Search
	attachmentErrors  map[string]error
	attachmentContent map[string][]byte
}

func (s *recordingPageSource) ResolvePageID(_ context.Context, space, title string) (string, error) {
	s.resolvedSpace = space
	s.resolvedTitle = title
	return "resolved", nil
}

func (s *recordingPageSource) GetPage(_ context.Context, pageID string, _ bool) (*goconfluence.Content, error) {
	if page := s.pages[pageID]; page != nil {
		return page, nil
	}
	return s.page, nil
}

func (s *recordingPageSource) GetAttachments(_ context.Context, pageID string, expanded *goconfluence.Search) (*goconfluence.Search, error) {
	if expanded != nil {
		return expanded, nil
	}
	if result := s.attachments[pageID]; result != nil {
		return result, nil
	}
	return &goconfluence.Search{}, nil
}

func (s *recordingPageSource) GetAttachment(_ context.Context, downloadURL string) ([]byte, error) {
	if err := s.attachmentErrors[downloadURL]; err != nil {
		return nil, err
	}
	return s.attachmentContent[downloadURL], nil
}

func (s *recordingPageSource) Search(_ context.Context, query goconfluence.SearchQuery) (*goconfluence.Search, error) {
	s.searchQueries = append(s.searchQueries, query)
	if s.search != nil {
		return s.search, nil
	}
	return &goconfluence.Search{}, nil
}

func TestAttachmentFailuresReturnPartialSuccessAndContinue(t *testing.T) {
	source := &recordingPageSource{
		attachments: map[string]*goconfluence.Search{
			"page": {Results: []goconfluence.Results{
				{Title: "good.txt", Links: &goconfluence.Links{Download: "/good"}},
				{Title: "bad.txt", Links: &goconfluence.Links{Download: "/bad"}},
			}},
		},
		attachmentErrors: map[string]error{
			"/bad": errors.New("download failed"),
		},
		attachmentContent: map[string][]byte{
			"/good": []byte("good content"),
		},
	}
	output := &recordingOutputWriter{
		files: make(map[string][]byte),
		json:  make(map[string]any),
	}
	options := ExportOptions{OutputDir: t.TempDir()}
	crawler := newCrawlerWithDependencies(source, &recordingMarkdownRenderer{}, output, options)
	page := &goconfluence.Content{
		ID:    "page",
		Title: "Page",
		Body:  goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>Page</p>"}},
	}

	err := crawler.attachments.downloadAttachments(context.Background(), "docs", page, nil)
	if _, ok := errors.AsType[*PartialSuccessError](err); !ok {
		t.Fatalf("downloadAttachments() error = %v, want PartialSuccessError", err)
	}
	if !strings.Contains(err.Error(), "bad.txt") || !strings.Contains(err.Error(), "download failed") {
		t.Errorf("partial success error = %q, want bad attachment details", err)
	}

	got := output.files[filepath.Join(options.OutputDir, "docs", "attachments", "good.txt")]
	if string(got) != "good content" {
		t.Errorf("good attachment = %q, want good content", got)
	}
}

func TestCrawlerCopiesRuntimeOptions(t *testing.T) {
	source := &recordingPageSource{}
	renderer := &recordingMarkdownRenderer{}
	output := &recordingOutputWriter{
		files: make(map[string][]byte),
		json:  make(map[string]any),
	}
	options := ExportOptions{
		Page:      "original-page",
		OutputDir: "original-output",
		Markdown:  flavor.MarkdownGFM,
	}
	crawler := newCrawlerWithDependencies(source, renderer, output, options)

	options.Page = "changed-page"
	options.OutputDir = "changed-output"

	got, err := crawler.retrievePageID(context.Background())
	if err != nil {
		t.Fatalf("retrievePageID() error = %v", err)
	}
	if got != "original-page" {
		t.Errorf("retrievePageID() = %q, want original-page", got)
	}
	if crawler.options.OutputDir != "original-output" {
		t.Errorf("runtime output directory = %q, want original-output", crawler.options.OutputDir)
	}
	if crawler.options.Markdown != flavor.MarkdownGFM {
		t.Errorf("runtime Markdown flavor = %q, want %q", crawler.options.Markdown, flavor.MarkdownGFM)
	}
}

func TestRetrievePageIDDecodesPlusSignsInPageTitle(t *testing.T) {
	source := &recordingPageSource{}
	crawler := newTestCrawler(source, ExportOptions{
		Space: "00010830B",
		Page:  "Architecture+Patterns+Catalog",
	})

	pageID, err := crawler.retrievePageID(context.Background())
	if err != nil {
		t.Fatalf("retrievePageID() error = %v", err)
	}
	if pageID != "resolved" {
		t.Errorf("page ID = %q, want resolved", pageID)
	}
	if source.resolvedSpace != "00010830B" || source.resolvedTitle != "Architecture Patterns Catalog" {
		t.Errorf("resolved page = (%q, %q), want space and title with decoded spaces", source.resolvedSpace, source.resolvedTitle)
	}
}

func TestRetrievePageIDUsesNumericIDWithSpaceProvided(t *testing.T) {
	source := &recordingPageSource{}
	crawler := newTestCrawler(source, ExportOptions{
		Space: "00010830B",
		Page:  "47283544",
	})

	pageID, err := crawler.retrievePageID(context.Background())
	if err != nil {
		t.Fatalf("retrievePageID() error = %v", err)
	}
	if pageID != "47283544" {
		t.Errorf("page ID = %q, want the supplied numeric ID", pageID)
	}
	if source.resolvedSpace != "" || source.resolvedTitle != "" {
		t.Errorf("numeric page ID was looked up as a title: (%q, %q)", source.resolvedSpace, source.resolvedTitle)
	}
}

func TestCrawlerUsesInjectedSourceRendererAndOutput(t *testing.T) {
	source := &recordingPageSource{page: &goconfluence.Content{
		ID:    "page",
		Title: "Page",
		Body: goconfluence.Body{Storage: goconfluence.Storage{
			Value: "<p>source content</p>",
		}},
		Children: &goconfluence.Children{Page: &goconfluence.Search{}},
	}}
	renderer := &recordingMarkdownRenderer{}
	output := &recordingOutputWriter{
		files: make(map[string][]byte),
		json:  make(map[string]any),
	}
	options := ExportOptions{
		OutputDir: "output",
		Markdown:  flavor.MarkdownGFM,
	}
	crawler := newCrawlerWithDependencies(source, renderer, output, options)

	if err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "page",
		mkDoc:     mkdocs.New("root", "root"),
	}); err != nil {
		t.Fatalf("crawlConfluence() error = %v", err)
	}
	if renderer.content != "<p>source content</p>" {
		t.Errorf("rendered content = %q, want source content", renderer.content)
	}
	if renderer.flavor != flavor.MarkdownGFM {
		t.Errorf("rendered flavor = %q, want %q", renderer.flavor, flavor.MarkdownGFM)
	}
	if got := string(output.files[filepath.Join("output", "docs", "index.md")]); got != "rendered" {
		t.Errorf("output file = %q, want rendered", got)
	}
}

func TestCrawlerHandlesMissingExpandedChildren(t *testing.T) {
	source := &recordingPageSource{page: &goconfluence.Content{
		ID:    "page",
		Title: "Page",
		Body:  goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>content</p>"}},
	}}
	output := &recordingOutputWriter{
		files: make(map[string][]byte),
		json:  make(map[string]any),
	}
	crawler := newCrawlerWithDependencies(source, &recordingMarkdownRenderer{}, output, ExportOptions{
		OutputDir:      "out",
		ExportChildren: true,
	})

	err := crawler.crawlConfluence(context.Background(), pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    "page",
		mkDoc:     mkdocs.New("root", "root"),
	})
	if err != nil {
		t.Fatalf("crawlConfluence() error = %v, want nil", err)
	}
	if len(output.files) != 1 {
		t.Errorf("wrote %d page files, want 1", len(output.files))
	}
}
