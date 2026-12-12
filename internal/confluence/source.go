package confluence

import (
	"context"
	"fmt"
	"io"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

// Source adapts the Confluence API client to the exporter's page-source interface.
type Source struct {
	api *goconfluence.API
}

// NewSource creates a page source and its Confluence API client.
func NewSource(options APIOptions) (*Source, error) {
	api, err := goconfluence.NewAPI(options.BaseURL, options.APIPath, "", options.Token)
	if err != nil {
		return nil, err
	}
	if options.HTTPClient != nil {
		client := *options.HTTPClient
		api.Client = &client
	} else {
		api.VerifyTLS(false)
	}
	api.SetLogger(options.Logger)
	api.SetTimeout(options.Timeout)
	if options.Concurrency > 0 {
		if err := api.SetMaxIdleConnsPerHost(options.Concurrency); err != nil {
			return nil, fmt.Errorf("configure HTTP connection pool: %w", err)
		}
	}
	return &Source{api: api}, nil
}

// ResolvePageID resolves a page ID from a space key and page title.
// A missing page is reported with *PageNotFoundError.
func (s *Source) ResolvePageID(ctx context.Context, space, pageTitle string) (string, error) {
	if space == "" {
		return pageTitle, nil
	}
	return s.getPageID(ctx, space, pageTitle)
}

// GetPage fetches a page and, if requested, its descendants.
func (s *Source) GetPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error) {
	return s.getPage(ctx, pageID, includeChildren)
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
