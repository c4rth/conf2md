package converter

import (
	"context"
	"io"

	"github.com/rs/zerolog"

	"conf2md/internal/confluenceplugin"
	"conf2md/internal/goconfluence"
)

// PageSource provides the Confluence operations needed by the crawler.
type PageSource interface {
	ResolvePageID(ctx context.Context, space, pageTitle string) (string, error)
	GetPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error)
	GetAttachments(ctx context.Context, pageID string, expanded *goconfluence.Search) (*goconfluence.Search, error)
	GetAttachment(ctx context.Context, downloadURL string) ([]byte, error)
	Search(ctx context.Context, query goconfluence.SearchQuery) (*goconfluence.Search, error)
}

// attachmentStreamer is implemented by sources that can stream an attachment instead of buffering it.
type attachmentStreamer interface {
	GetAttachmentTo(ctx context.Context, downloadURL string, w io.Writer) error
}

// streamingOutputWriter is implemented by writers that can create a file from a stream.
type streamingOutputWriter interface {
	WriteFileStream(path string, write func(io.Writer) error) error
}

// MarkdownRenderer converts Confluence HTML to Markdown.
type MarkdownRenderer interface {
	Render(ctx context.Context, page *goconfluence.Content, flavor string) (RenderResult, error)
}

// RenderResult is the Markdown of a page, the pages it references, and the
// Gliffy diagrams that the page and those pages embed from other pages.
type RenderResult struct {
	Markdown        []byte
	ReferencedPages []*goconfluence.Content
	// GliffyReferences is keyed by the ID of the page that embeds the diagrams.
	GliffyReferences map[string][]confluenceplugin.GliffyReference
}

// OutputWriter reads and writes the files of an export.
type OutputWriter interface {
	WriteFile(path string, data []byte) error
	WriteJSONFile(path string, value any) error
	ReadFile(path string) ([]byte, error)
	RemoveDir(basePath, dirName string) error
}

type markdownRenderer struct {
	resolver     *confluenceplugin.Resolver
	defaultSpace string
	logger       zerolog.Logger
}

// pageReleaser is implemented by renderers that cache referenced pages.
type pageReleaser interface {
	Release(pageIDs ...string)
}

// Release drops the cached copies of the given referenced pages.
func (r markdownRenderer) Release(pageIDs ...string) {
	r.resolver.Forget(pageIDs...)
}

// Render converts a page to Markdown in the given flavor.
func (r markdownRenderer) Render(ctx context.Context, page *goconfluence.Content, flavor string) (RenderResult, error) {
	return renderConfluencePageWithLogger(ctx, page, flavor, r.resolver, r.defaultSpace, r.logger)
}
