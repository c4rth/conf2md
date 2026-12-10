package confluence

import (
	"context"
	"io"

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

// ResolvePageID resolves a page ID from a space key and page title.
func (s *Source) ResolvePageID(ctx context.Context, space, pageTitle string) (string, error) {
	if space == "" {
		return pageTitle, nil
	}
	return GetPageID(ctx, s.api, space, pageTitle)
}

// GetPage fetches a page and, if requested, its descendants.
func (s *Source) GetPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error) {
	return GetPage(ctx, s.api, pageID, includeChildren)
}

// GetAttachments completes an expanded attachment listing, or fetches one if none was supplied.
func (s *Source) GetAttachments(ctx context.Context, pageID string, expanded *goconfluence.Search) (*goconfluence.Search, error) {
	return s.api.CompleteChildContent(ctx, pageID, "attachment", expanded)
}

// GetAttachment downloads an attachment from its download URL.
func (s *Source) GetAttachment(ctx context.Context, downloadURL string) ([]byte, error) {
	content, err := s.api.GetAttachmentByURL(ctx, downloadURL)
	if err != nil {
		return nil, err
	}
	return content, nil
}

// GetAttachmentTo streams an attachment from its download URL to w.
func (s *Source) GetAttachmentTo(ctx context.Context, downloadURL string, w io.Writer) error {
	_, err := s.api.GetAttachmentTo(ctx, downloadURL, w)
	return err
}

// Search runs a CQL search.
func (s *Source) Search(ctx context.Context, query goconfluence.SearchQuery) (*goconfluence.Search, error) {
	return s.api.Search(ctx, query)
}
