package converter

import (
	"context"

	"conf2md/internal/goconfluence"
)

// PageSource provides the Confluence operations needed by the crawler.
type PageSource interface {
	ResolvePageID(ctx context.Context, space, pageTitle string) (string, error)
	GetPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error)
	GetAttachments(ctx context.Context, pageID string) (*goconfluence.Search, error)
	GetAttachment(ctx context.Context, downloadURL string) ([]byte, error)
}

// MarkdownRenderer converts Confluence HTML to Markdown.
type MarkdownRenderer interface {
	Render(content, flavor string) ([]byte, error)
}

// OutputWriter writes generated files and JSON.
type OutputWriter interface {
	WriteFile(path string, data []byte) error
	WriteJSONFile(path string, value any) error
}

type markdownRenderer struct{}

func (markdownRenderer) Render(content, flavor string) ([]byte, error) {
	return convertConfluenceToMarkdownFlavor(content, flavor)
}
