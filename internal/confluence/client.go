package confluence

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/c4rth/conf2md/internal/goconfluence"

	"github.com/rs/zerolog"
)

// DefaultTimeout bounds each Confluence HTTP request.
const DefaultTimeout = goconfluence.DefaultTimeout

// PageNotFoundError reports that no page has the given title in the space.
type PageNotFoundError struct {
	Space string
	Title string
}

func (e *PageNotFoundError) Error() string {
	return fmt.Sprintf("no page found with title %q in space %q", e.Title, e.Space)
}

// APIOptions contains the connection settings needed to create a Confluence API client.
type APIOptions struct {
	BaseURL     string
	APIPath     string
	Token       string
	Timeout     time.Duration
	Concurrency int
	Logger      zerolog.Logger
	HTTPClient  *http.Client
}

// getPage fetches a page and, if requested, its descendants.
func (s *Source) getPage(ctx context.Context, pageID string, includeChildren bool) (*goconfluence.Content, error) {
	expand := []string{"body.storage", "children.page", "space", "children.attachment.metadata"}
	if includeChildren {
		expand[1] = "children.page.extensions.position"
	}
	c, err := s.api.GetContentByID(ctx, pageID, goconfluence.ContentQuery{
		Expand: expand,
		Limit:  200,
	})
	if err != nil {
		return nil, fmt.Errorf("get content by ID: %w", err)
	}
	if includeChildren {
		if err := s.populateOrderedChildPages(ctx, c); err != nil {
			return nil, err
		}
	}

	return c, nil
}

func (s *Source) populateOrderedChildPages(ctx context.Context, page *goconfluence.Content) error {
	if page == nil || page.Children == nil || page.Children.Page == nil {
		return nil
	}
	children := page.Children.Page
	if len(children.Results) == 0 {
		return nil
	}
	if children.Links.Next != "" {
		allChildren, err := s.api.CompleteChildContent(ctx, page.ID, "page", children)
		if err != nil {
			return fmt.Errorf("get child pages for %s: %w", page.ID, err)
		}
		children = allChildren
		page.Children.Page = children
	}
	s.sortChildPages(children.Results)
	return nil
}

// sortChildPages sorts Confluence child pages in the order shown in the Confluence sidebar:
// pages with an explicit numeric extensions.position come first (ascending), followed by
// pages without an explicit position ("none" or null) sorted case-insensitively by title.
func (s *Source) sortChildPages(children []goconfluence.Results) {
	slices.SortStableFunc(children, func(a, b goconfluence.Results) int {
		posA, hasPosA := childPagePosition(a)
		posB, hasPosB := childPagePosition(b)
		if hasPosA && hasPosB {
			if c := cmp.Compare(posA, posB); c != 0 {
				return c
			}
		} else if hasPosA != hasPosB {
			if hasPosA {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		return cmp.Compare(a.Title, b.Title)
	})
}

func childPagePosition(child goconfluence.Results) (int64, bool) {
	if child.Extensions == nil {
		return 0, false
	}
	raw := bytes.TrimSpace(child.Extensions.Position)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return 0, false
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil || s == "" || strings.EqualFold(s, "none") {
			return 0, false
		}
		pos, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, false
		}
		return pos, true
	}
	var num json.Number
	if err := json.Unmarshal(raw, &num); err != nil {
		return 0, false
	}
	if pos, err := num.Int64(); err == nil {
		return pos, true
	}
	f, err := num.Float64()
	if err != nil {
		return 0, false
	}
	return int64(f), true
}

// getPageID resolves a page ID from a space key and page title.
// A missing page is reported with *PageNotFoundError.
func (s *Source) getPageID(ctx context.Context, spaceKey string, pageTitle string) (string, error) {
	spaceKey = strings.Trim(spaceKey, `'"`)
	pageTitle = strings.Trim(pageTitle, `'"`)
	results, err := s.api.GetContent(ctx, goconfluence.ContentQuery{
		SpaceKey: spaceKey,
		Title:    pageTitle,
	})
	if err != nil {
		return "", fmt.Errorf("search for page ID: %w", err)
	}
	if len(results.Results) == 0 {
		return "", &PageNotFoundError{Space: spaceKey, Title: pageTitle}
	}
	if len(results.Results) > 1 {
		logger := s.api.Logger()
		logger.Warn().Str("title", pageTitle).Str("space", spaceKey).Msg("multiple pages found; using the first one")
	}
	return results.Results[0].ID, nil
}
