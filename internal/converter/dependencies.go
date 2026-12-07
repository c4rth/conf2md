package converter

import (
	"context"

	"conf2md/internal/confluence"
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

type confluencePageSource struct {
	api *goconfluence.API
}

func (s *confluencePageSource) ResolvePageID(ctx context.Context, space, pageTitle string) (string, error) {
	if space == "" {
		return pageTitle, nil
	}
	return confluence.GetPageID(ctx, s.api, space, pageTitle)
}

func (s *confluencePageSource) GetPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error) {
	return confluence.GetConfluencePage(ctx, s.api, pageID, includeChildren)
}

func (s *confluencePageSource) GetAttachments(ctx context.Context, pageID string) (*goconfluence.Search, error) {
	return s.api.GetAttachments(ctx, pageID)
}

func (s *confluencePageSource) GetAttachment(ctx context.Context, downloadURL string) ([]byte, error) {
	content, err := s.api.GetAttachmentByUrl(ctx, downloadURL)
	if err != nil {
		return nil, err
	}
	return *content, nil
}

type markdownRenderer struct{}

func (markdownRenderer) Render(content, flavor string) ([]byte, error) {
	return convertConfluenceToMarkdownFlavor(content, flavor)
}
