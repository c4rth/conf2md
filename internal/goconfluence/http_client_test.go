package goconfluence

import (
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestAPIWithClient(baseURL string, client *http.Client) (*API, error) {
	api, err := NewAPI(baseURL, "", "", "")
	if err != nil {
		return nil, err
	}
	api.Client = client
	return api, nil
}

func TestHTTPClientReusesWorkerConnectionsAndDecodesGzip(t *testing.T) {
	const workers = 6
	var arrived atomic.Int32
	ready := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if arrived.Add(1) == workers {
			close(ready)
		}
		select {
		case <-ready:
		case <-r.Context().Done():
			return
		}
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Error("client did not negotiate gzip")
		}
		w.Header().Set("Content-Encoding", "gzip")
		writer := gzip.NewWriter(w)
		if _, err := writer.Write([]byte("attachment content")); err != nil {
			t.Error(err)
		}
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	api, err := NewAPI(server.URL, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer api.Client.CloseIdleConnections()
	if err := api.SetMaxIdleConnsPerHost(workers); err != nil {
		t.Fatal(err)
	}
	client := api.Client
	transport := api.Client.Transport

	wave := func() int32 {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var reused atomic.Int32
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				trace := &httptrace.ClientTrace{
					GotConn: func(info httptrace.GotConnInfo) {
						if info.Reused {
							reused.Add(1)
						}
					},
				}
				ctx := httptrace.WithClientTrace(ctx, trace)
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
				if err != nil {
					t.Error(err)
					return
				}
				body, err := api.Request(req)
				if err != nil {
					t.Error(err)
					return
				}
				if string(body) != "attachment content" {
					t.Errorf("decoded response = %q", body)
				}
			})
		}
		wg.Wait()
		return reused.Load()
	}
	if reused := wave(); reused != 0 {
		t.Fatalf("first wave reused %d connections; expected %d separate connections", reused, workers)
	}
	if reused := wave(); reused != workers {
		t.Errorf("second wave reused %d connections, want %d", reused, workers)
	}
	if api.Client != client || api.Client.Transport != transport {
		t.Error("requests replaced the shared HTTP client or transport")
	}
}

func TestHTTPClientNegotiatesHTTP2(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.Proto)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	api, err := NewAPI(server.URL, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	api.VerifyTLS(false)
	defer api.Client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := api.Request(req)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "HTTP/2.0" {
		t.Errorf("protocol = %q, want HTTP/2.0", body)
	}
}
