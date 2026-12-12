package confluence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

func TestNewSourceSizesConnectionPoolForWorkers(t *testing.T) {
	const workers = 128
	source, err := NewSource(APIOptions{
		BaseURL:     "https://example.test",
		Concurrency: workers,
	})
	if err != nil {
		t.Fatal(err)
	}
	api := source.api
	for _, verifyTLS := range []bool{false, true} {
		t.Run(fmt.Sprintf("verify-tls-%t", verifyTLS), func(t *testing.T) {
			api.VerifyTLS(verifyTLS)
			tr, ok := api.Client.Transport.(*http.Transport)
			if !ok {
				t.Fatal("expected an HTTP transport")
			}
			if tr.MaxIdleConnsPerHost < workers || tr.MaxIdleConns < workers {
				t.Errorf("idle pool limits = %d per host, %d global; want at least %d",
					tr.MaxIdleConnsPerHost, tr.MaxIdleConns, workers)
			}
			if !tr.ForceAttemptHTTP2 || tr.DisableCompression {
				t.Error("HTTP/2 and compression must be enabled")
			}
			if tr.DialContext == nil || tr.TLSHandshakeTimeout <= 0 {
				t.Error("dialer and bounded TLS handshake must be configured")
			}
		})
	}
}

func TestMissingPageQuotesTitleAndSpace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"results":[]}`)
	}))
	defer server.Close()
	source, err := NewSource(APIOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = source.ResolvePageID(t.Context(), " \t", "")
	if want := `no page found with title "" in space " \t"`; err == nil || err.Error() != want {
		t.Errorf("ResolvePageID() error = %v, want %s", err, want)
	}
	if notFound, ok := errors.AsType[*PageNotFoundError](err); !ok || notFound.Space != " \t" || notFound.Title != "" {
		t.Errorf("ResolvePageID() error = %#v, want *PageNotFoundError for the space and title", err)
	}
}

func TestSortChildPages(t *testing.T) {
	children := []goconfluence.Results{
		{ID: "1", Title: "Zeta", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`"none"`)}},
		{ID: "2", Title: "Third", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`30`)}},
		{ID: "3", Title: "alpha", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`"none"`)}},
		{ID: "4", Title: "First", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`-5`)}},
		{ID: "5", Title: "Second", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`10`)}},
		{ID: "6", Title: "Beta"},
	}

	(&Source{}).sortChildPages(children)

	got := make([]string, len(children))
	for i, child := range children {
		got[i] = child.Title
	}
	want := []string{"First", "Second", "Third", "alpha", "Beta", "Zeta"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SortChildPages() = %v, want %v", got, want)
	}
}

func TestGetPageOrdersExpandedChildrenWithoutExtraRequest(t *testing.T) {
	childEndpointCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/content/100":
			if got, want := r.URL.Query().Get("expand"), "body.storage,children.page.extensions.position,space,children.attachment.metadata"; got != want {
				t.Errorf("expand = %q, want %q", got, want)
			}
			if r.URL.Query().Get("limit") != "200" {
				t.Errorf("page expansion limit = %q, want 200", r.URL.Query().Get("limit"))
			}
			_ = json.NewEncoder(w).Encode(goconfluence.Content{
				ID:    "100",
				Title: "Parent",
				Children: &goconfluence.Children{Page: &goconfluence.Search{
					// A full listing without a next link is complete, even when a page has no position.
					Limit: 2,
					Results: []goconfluence.Results{
						{ID: "2", Title: "Second"},
						{ID: "1", Title: "First", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`10`)}},
					},
				}},
			})
		case "/content/100/child/page":
			childEndpointCalled = true
			http.NotFound(w, r)
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	source, err := NewSource(APIOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	page, err := source.GetPage(context.Background(), "100", true)
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}
	if childEndpointCalled {
		t.Error("expected inline expanded positions to avoid calling /child/page")
	}
	got := []string{page.Children.Page.Results[0].ID, page.Children.Page.Results[1].ID}
	want := []string{"1", "2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("child IDs = %v, want %v", got, want)
	}
}

func TestGetPageFetchesOnlyRemainingChildren(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/content/100":
			_ = json.NewEncoder(w).Encode(goconfluence.Content{
				ID:    "100",
				Title: "Parent",
				Children: &goconfluence.Children{Page: &goconfluence.Search{
					Limit: 1,
					Links: goconfluence.SearchLinks{Next: "/content/100/child/page?start=1&limit=1"},
					Results: []goconfluence.Results{
						{ID: "2", Title: "B Page", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`5`)}},
					},
				}},
			})
		case "/content/100/child/page":
			if r.URL.Query().Get("start") != "1" {
				t.Errorf("refetched expanded children: %s", r.URL)
			}
			if got, want := r.URL.Query().Get("expand"), "extensions.position"; got != want {
				t.Errorf("child/page expand = %q, want %q", got, want)
			}
			_ = json.NewEncoder(w).Encode(goconfluence.Search{
				Limit: 25,
				Results: []goconfluence.Results{
					{ID: "1", Title: "A Page", Extensions: &goconfluence.Extensions{Position: json.RawMessage(`15`)}},
				},
			})
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	source, err := NewSource(APIOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	page, err := source.GetPage(context.Background(), "100", true)
	if err != nil {
		t.Fatalf("GetPage() error = %v", err)
	}
	got := []string{page.Children.Page.Results[0].ID, page.Children.Page.Results[1].ID}
	want := []string{"2", "1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("child IDs = %v, want %v", got, want)
	}
}
