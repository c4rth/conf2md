package exporter

import (
	"net/http/httptest"
	"testing"

	"github.com/c4rth/conf2md/internal/confluence"
)

func newTestConfluenceSource(t *testing.T, server *httptest.Server) *confluence.Source {
	t.Helper()
	source, err := confluence.NewSource(confluence.APIOptions{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return source
}
