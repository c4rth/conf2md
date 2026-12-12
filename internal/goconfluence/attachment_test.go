package goconfluence

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetAttachmentToStreamsBodyAndReportsErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.Error(w, "nope", http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(strings.Repeat("x", 100000)))
	}))
	defer server.Close()
	api, err := newTestAPIWithClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	written, err := api.GetAttachmentTo(context.Background(), "/file", &out)
	if err != nil || written != 100000 || out.Len() != 100000 {
		t.Fatalf("GetAttachmentTo() = %d, %v; buffer has %d bytes", written, err, out.Len())
	}

	out.Reset()
	_, err = api.GetAttachmentTo(context.Background(), "/missing", &out)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.StatusCode != http.StatusNotFound ||
		!strings.Contains(err.Error(), `download attachment "/missing"`) || out.Len() != 0 {
		t.Errorf("GetAttachmentTo() error = %v, wrote %d bytes; want attachment path, wrapped 404 and no output", err, out.Len())
	}
}

func TestGetAttachmentByURLReturnsBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("attachment content"))
	}))
	defer server.Close()
	api, err := newTestAPIWithClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	got, err := api.GetAttachmentByURL(context.Background(), "/file")
	if err != nil {
		t.Fatalf("GetAttachmentByURL() error = %v", err)
	}
	if string(got) != "attachment content" {
		t.Errorf("GetAttachmentByURL() = %q, want %q", got, "attachment content")
	}
}
