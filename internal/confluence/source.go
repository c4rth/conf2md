package confluence

import (
	"context"

	"conf2md/internal/goconfluence"
)

// Source adapts the Confluence API client to the exporter's page-source interface.
type Source struct {
	api *goconfluence.API
}

// NewSource creates a page source backed by a Confluence API client.
func NewSource(api *goconfluence.API) *Source {
	return &Source{api: api}
}

func (s *Source) ResolvePageID(ctx context.Context, space, pageTitle string) (string, error) {
	if space == "" {
		return pageTitle, nil
	}
	return GetPageID(ctx, s.api, space, pageTitle)
}

func (s *Source) GetPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error) {
	return GetConfluencePage(ctx, s.api, pageID, includeChildren)
}

func (s *Source) GetAttachments(ctx context.Context, pageID string) (*goconfluence.Search, error) {
	return s.api.GetAttachments(ctx, pageID)
}

func (s *Source) GetAttachment(ctx context.Context, downloadURL string) ([]byte, error) {
	content, err := s.api.GetAttachmentByUrl(ctx, downloadURL)
	if err != nil {
		return nil, err
	}
	return *content, nil
}
