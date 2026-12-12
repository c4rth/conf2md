package goconfluence

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

func (a *API) attachmentRequest(ctx context.Context, downloadURL string) (*http.Request, error) {
	ep, err := url.ParseRequestURI(a.BaseURL.String() + downloadURL)
	if err != nil {
		return nil, fmt.Errorf("parse attachment download URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create download request for attachment %q: %w", ep.EscapedPath(), err)
	}
	return req, nil
}

// GetAttachmentByURL returns the attachment body from its download URL.
func (a *API) GetAttachmentByURL(ctx context.Context, downloadURL string) ([]byte, error) {
	req, err := a.attachmentRequest(ctx, downloadURL)
	if err != nil {
		return nil, err
	}

	res, err := a.Request(req)
	if err != nil {
		return nil, fmt.Errorf("download attachment %q: %w", req.URL.EscapedPath(), err)
	}
	return res, nil
}

// GetAttachmentTo streams an attachment to w without holding it in memory and returns the number of bytes copied.
func (a *API) GetAttachmentTo(ctx context.Context, downloadURL string, w io.Writer) (int64, error) {
	req, err := a.attachmentRequest(ctx, downloadURL)
	if err != nil {
		return 0, err
	}
	resp, err := a.send(req, a.traceEnabled())
	if err != nil {
		return 0, fmt.Errorf("download attachment %q: %w", req.URL.EscapedPath(), err)
	}
	defer resp.Body.Close()
	written, err := io.Copy(w, resp.Body)
	if err != nil {
		return written, fmt.Errorf("copy attachment body for %q: %w", req.URL.EscapedPath(), err)
	}
	return written, nil
}
