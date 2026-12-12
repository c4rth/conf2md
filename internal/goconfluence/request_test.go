package goconfluence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

func TestJSONRequestBodies(t *testing.T) {
	content := &Content{Title: "Example"}
	tests := []struct {
		name string
		body any
		send func(*API, *url.URL) error
	}{
		{"content", content, func(api *API, endpoint *url.URL) error {
			_, err := api.SendContentRequest(context.Background(), endpoint, http.MethodPost, content)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, err := json.Marshal(tt.body)
			if err != nil {
				t.Fatal(err)
			}
			api := &API{Client: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				got, err := io.ReadAll(req.Body)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("request body = %q, want %q", got, want)
				}
				if req.Header.Get("Content-Type") != "application/json" || req.ContentLength != int64(len(want)) {
					t.Error("JSON content type or content length changed")
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			})}}
			endpoint, err := url.Parse("http://example.test")
			if err != nil {
				t.Fatal(err)
			}
			if err := tt.send(api, endpoint); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEmptyResponseIsNotBareEOF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()

	for _, level := range []zerolog.Level{zerolog.InfoLevel, zerolog.TraceLevel} {
		t.Run(level.String(), func(t *testing.T) {
			api, err := newTestAPIWithClient(server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			api.SetLogger(zerolog.New(io.Discard).Level(level))
			endpoint, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}

			_, err = api.GetContent(t.Context(), ContentQuery{Title: "x"})
			if !errors.Is(err, errEmptyResponse) || errors.Is(err, io.EOF) {
				t.Errorf("GetContent() error = %v, want errEmptyResponse and not io.EOF", err)
			}
			_, err = api.SendSearchRequest(t.Context(), endpoint, http.MethodGet)
			if !errors.Is(err, errEmptyResponse) || errors.Is(err, io.EOF) {
				t.Errorf("SendSearchRequest() error = %v, want errEmptyResponse and not io.EOF", err)
			}
			if _, err := api.SendContentRequest(t.Context(), endpoint, http.MethodDelete, nil); err != nil {
				t.Errorf("SendContentRequest() error = %v, want an empty response to be accepted", err)
			}
		})
	}
}

func TestGetContentEscapesQueryParameters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Query().Get("title"), "Traffic routing"; got != want {
			t.Errorf("title query parameter = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("spaceKey"), "00010830B"; got != want {
			t.Errorf("spaceKey query parameter = %q, want %q", got, want)
		}
		if strings.Contains(r.RequestURI, "Traffic routing") {
			t.Errorf("request URI contains an unescaped space: %q", r.RequestURI)
		}
		_, _ = io.WriteString(w, `{"results":[]}`)
	}))
	defer server.Close()

	api, err := newTestAPIWithClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.GetContent(context.Background(), ContentQuery{
		SpaceKey: "00010830B",
		Title:    "Traffic routing",
	}); err != nil {
		t.Fatalf("GetContent() error = %v", err)
	}
}

func TestSearchUsesConfiguredContentSearchEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/custom/rest/api/content/search"; got != want {
			t.Errorf("search path = %q, want %q", got, want)
		}
		query := r.URL.Query()
		if got, want := query.Get("cql"), `label = "report"`; got != want {
			t.Errorf("CQL query = %q, want %q", got, want)
		}
		if got, want := query.Get("cqlcontext"), `{"spaceKey":"TEST"}`; got != want {
			t.Errorf("CQL context = %q, want %q", got, want)
		}
		if got, want := query.Get("limit"), "100"; got != want {
			t.Errorf("limit = %q, want %q", got, want)
		}
		if got, want := query.Get("start"), "100"; got != want {
			t.Errorf("start = %q, want %q", got, want)
		}
		_, _ = io.WriteString(w, `{"results":[]}`)
	}))
	defer server.Close()

	api, err := NewAPI(server.URL, "/custom/rest/api", "", "")
	if err != nil {
		t.Fatal(err)
	}
	api.Client = server.Client()
	if _, err := api.Search(context.Background(), SearchQuery{
		CQL:        `label = "report"`,
		CQLContext: `{"spaceKey":"TEST"}`,
		Limit:      100,
		Start:      100,
	}); err != nil {
		t.Fatalf("Search() error = %v", err)
	}
}

func TestGetContentByIDIdentifiesInvalidJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `not JSON`)
	}))
	defer server.Close()
	for _, level := range []zerolog.Level{zerolog.InfoLevel, zerolog.TraceLevel} {
		t.Run(level.String(), func(t *testing.T) {
			api, err := newTestAPIWithClient(server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			api.SetLogger(zerolog.New(io.Discard).Level(level))
			_, err = api.GetContentByID(t.Context(), "42", ContentQuery{Title: "private-title"})
			if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
				t.Fatalf("GetContentByID() error = %v, want a wrapped JSON syntax error", err)
			}
			if !strings.Contains(err.Error(), "/content/42") || !strings.Contains(err.Error(), "decode JSON response") ||
				strings.Contains(err.Error(), "private-title") {
				t.Errorf("error = %v, want endpoint and decode operation without the query", err)
			}
		})
	}
}

func TestRequestTraceLogging(t *testing.T) {
	tests := []struct {
		name        string
		level       zerolog.Level
		contentType string
		body        string
		wantDump    bool
	}{
		{"disabled", zerolog.InfoLevel, "application/json", `{"payload":"value"}`, false},
		{"debug", zerolog.DebugLevel, "text/plain; charset=utf-8", "text payload", false},
		{"trace text", zerolog.TraceLevel, "text/plain; charset=utf-8", "text payload", true},
		{"trace json", zerolog.TraceLevel, "application/problem+json", `{"payload":"value"}`, true},
		{"trace binary", zerolog.TraceLevel, "application/octet-stream", "binary payload", false},
		{"trace detected binary", zerolog.TraceLevel, "", "\x00binary payload", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			body := &countingReader{Reader: strings.NewReader(tt.body)}
			req, err := http.NewRequest(http.MethodPost, "http://example.test", body)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", tt.contentType)
			req.Header.Set("Authorization", "Bearer secret-token")
			api := &API{
				logger: zerolog.New(&output).Level(tt.level),
				Client: &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
					if !tt.wantDump && body.reads != 0 {
						t.Error("logging read the request body before transport")
					}
					sent, err := io.ReadAll(r.Body)
					if err != nil {
						t.Fatal(err)
					}
					if string(sent) != tt.body {
						t.Errorf("request body = %q, want %q", sent, tt.body)
					}
					if r.Header.Get("Authorization") != "Bearer secret-token" {
						t.Error("logging changed authorization on the outgoing request")
					}
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{tt.contentType}},
						Body:       io.NopCloser(strings.NewReader(tt.body)),
					}, nil
				})}}
			got, err := api.Request(req)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.body {
				t.Errorf("response body = %q, want %q", got, tt.body)
			}
			if strings.Contains(output.String(), "secret-token") {
				t.Error("debug output contains authorization token")
			}
			if tt.level == zerolog.InfoLevel && output.Len() != 0 {
				t.Errorf("unexpected debug output: %s", output.String())
			}
			if tt.wantDump && !strings.Contains(output.String(), "payload") {
				t.Errorf("text payload missing from debug output: %s", output.String())
			}
			if !tt.wantDump && strings.Contains(output.String(), "payload") {
				t.Errorf("payload unexpectedly logged: %s", output.String())
			}
		})
	}
}

func TestTraceResponseKeepsTruncatedBodyOutOfMessage(t *testing.T) {
	var logs bytes.Buffer
	api := &API{logger: zerolog.New(&logs).Level(zerolog.TraceLevel)}
	body := strings.Repeat("x", traceBodyLimit) + "tail"
	api.traceResponse(&http.Response{Header: http.Header{"Content-Type": {"text/plain"}}}, []byte(body))

	var event struct {
		Message, Body string
		Bytes         int
		Truncated     bool
	}
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if event.Message != "HTTP response body" || event.Body != body[:traceBodyLimit] || event.Bytes != len(body) || !event.Truncated {
		t.Errorf("trace event: message=%q body length=%d bytes=%d truncated=%t", event.Message, len(event.Body), event.Bytes, event.Truncated)
	}
}

type countingReader struct {
	io.Reader
	reads int
}

func (r *countingReader) Read(p []byte) (int, error) {
	r.reads++
	return r.Reader.Read(p)
}

func TestRequestStatusHandling(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantBody   string
		wantError  string
	}{
		{
			name:       "accepted response",
			statusCode: http.StatusAccepted,
			body:       `{"ok":true}`,
			wantBody:   `{"ok":true}`,
		},
		{
			name:       "no content response",
			statusCode: http.StatusNoContent,
		},
		{
			name:       "client error includes body",
			statusCode: http.StatusNotFound,
			body:       "page does not exist",
			wantError:  `404 Not Found: "page does not exist"`,
		},
		{
			name:       "server error includes bounded body",
			statusCode: http.StatusInternalServerError,
			body:       strings.Repeat("x", 1100),
			wantError:  `internal server error: 500 Internal Server Error: "` + strings.Repeat("x", 1024) + `..."`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.statusCode)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			req, err := http.NewRequest(http.MethodGet, server.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			api := &API{Client: server.Client()}

			got, err := api.Request(req)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("Request() error = %v, want it to contain %q", err, tt.wantError)
				}
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("Request() error type = %T, want *APIError", err)
				}
				if apiErr.StatusCode != tt.statusCode {
					t.Errorf("APIError.StatusCode = %d, want %d", apiErr.StatusCode, tt.statusCode)
				}
				if apiErr.Status == "" {
					t.Error("APIError.Status is empty")
				}
				wantBody := tt.body
				if len(wantBody) > 1024 {
					wantBody = wantBody[:1024]
				}
				if apiErr.Body != wantBody {
					t.Errorf("APIError.Body = %q, want %q", apiErr.Body, wantBody)
				}
				return
			}
			if err != nil {
				t.Fatalf("Request() error = %v", err)
			}
			if string(got) != tt.wantBody {
				t.Errorf("Request() body = %q, want %q", got, tt.wantBody)
			}
		})
	}
}

func TestRequestClosesBodyWhenReadingFails(t *testing.T) {
	tests := []struct {
		statusCode int
		status     string
		wantError  string
	}{
		{http.StatusOK, "200 OK", "read response body: read failed"},
		{http.StatusNotFound, "404 Not Found", "request failed: 404 Not Found: read response body: read failed"},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			body := &failingReadCloser{err: errors.New("read failed")}
			api := &API{Client: &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: tt.statusCode,
					Status:     tt.status,
					Body:       body,
					Header:     make(http.Header),
				}, nil
			})}}
			req, err := http.NewRequest(http.MethodGet, "http://example.test", nil)
			if err != nil {
				t.Fatal(err)
			}

			_, err = api.Request(req)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("Request() error = %v, want it to contain %q", err, tt.wantError)
			}
			if tt.statusCode != http.StatusOK {
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("Request() error type = %T, want *APIError", err)
				}
				if !errors.Is(err, body.err) {
					t.Errorf("Request() error = %v, want it to wrap %v", err, body.err)
				}
			}
			if !body.closed {
				t.Fatal("response body was not closed after read failure")
			}
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type failingReadCloser struct {
	err    error
	closed bool
}

func (r *failingReadCloser) Read([]byte) (int, error) {
	return 0, r.err
}

func (r *failingReadCloser) Close() error {
	r.closed = true
	return nil
}

func newStalledServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server
}

func TestRequestHonorsContextCancellation(t *testing.T) {
	server := newStalledServer(t)
	api, err := newTestAPIWithClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	done := make(chan error, 1)
	go func() {
		_, err := api.GetContentByID(ctx, "1", ContentQuery{})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("GetContentByID() error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request was not cancelled")
	}
}

func TestRequestHonorsClientTimeout(t *testing.T) {
	server := newStalledServer(t)
	api, err := NewAPI(server.URL, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	api.SetTimeout(50 * time.Millisecond)

	start := time.Now()
	_, err = api.GetContentByID(context.Background(), "1", ContentQuery{})
	netErr, ok := errors.AsType[net.Error](err)
	if !ok || !netErr.Timeout() {
		t.Fatalf("GetContentByID() error = %v, want timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("request took %s despite timeout", elapsed)
	}
}

func TestNewAPIUsesDefaultTimeoutAndVerifyTLSPreservesIt(t *testing.T) {
	api, err := NewAPI("https://example.test", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if api.Client.Timeout != DefaultTimeout {
		t.Fatalf("default timeout = %s, want %s", api.Client.Timeout, DefaultTimeout)
	}
	api.SetTimeout(5 * time.Second)
	api.VerifyTLS(false)
	if api.Client.Timeout != 5*time.Second {
		t.Fatalf("timeout after VerifyTLS = %s, want 5s", api.Client.Timeout)
	}
}
