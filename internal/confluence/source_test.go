package confluence

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

func TestExpandedAttachmentsFetchOnlyRemainingPages(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/content/page/child/attachment" || r.URL.Query().Get("start") != "1" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		if r.URL.Query().Get("expand") != "metadata" {
			t.Errorf("attachment metadata not requested: %s", r.URL)
		}
		_ = json.NewEncoder(w).Encode(goconfluence.Search{
			// A full final page with no next link must not trigger an empty trailing request.
			Limit: 1, Results: []goconfluence.Results{{ID: "second"}},
		})
	}))
	defer server.Close()
	source, err := NewSource(APIOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	expanded := &goconfluence.Search{
		Limit: 1, Results: []goconfluence.Results{{ID: "first"}},
		Links: goconfluence.SearchLinks{Next: "/content/page/child/attachment?start=1&limit=1"},
	}
	attachments, err := source.GetAttachments(t.Context(), "page", expanded)
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{attachments.Results[0].ID, attachments.Results[1].ID}; !reflect.DeepEqual(got, []string{"first", "second"}) {
		t.Errorf("attachment IDs = %v", got)
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1", requests)
	}
	if _, err := source.GetAttachments(t.Context(), "page", attachments); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Errorf("complete expanded listing triggered another request")
	}
}
