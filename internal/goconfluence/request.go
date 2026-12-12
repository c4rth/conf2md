package goconfluence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// traceBodyLimit bounds how much of a response body a trace line copies.
const traceBodyLimit = 8 << 10

// errEmptyResponse reports a successful response without a JSON body.
var errEmptyResponse = errors.New("empty response body")

// APIError reports a non-2xx response from the Confluence API.
type APIError struct {
	// StatusCode is the HTTP status code returned by the server.
	StatusCode int
	// Status is the HTTP status text returned by the server.
	Status string
	// Body is a bounded response body snippet.
	Body string

	bodyTruncated bool
	cause         error
}

func (e *APIError) Error() string {
	message := "request failed"
	switch e.StatusCode {
	case http.StatusUnauthorized:
		message = "authentication failed"
	case http.StatusServiceUnavailable:
		message = "service is not available"
	case http.StatusInternalServerError:
		message = "internal server error"
	case http.StatusConflict:
		message = "conflict"
	}

	errMsg := fmt.Sprintf("%s: %s", message, e.Status)
	if e.cause != nil {
		return fmt.Sprintf("%s: read response body: %v", errMsg, e.cause)
	}
	snippet := strings.TrimSpace(e.Body)
	if e.bodyTruncated && snippet != "" {
		snippet += "..."
	}
	if snippet != "" {
		errMsg += fmt.Sprintf(": %q", snippet)
	}
	return errMsg
}

func (e *APIError) Unwrap() error {
	return e.cause
}

// traceEnabled reports whether trace logging is on; Request checks it once so a
// disabled trace costs nothing per request.
func (a *API) traceEnabled() bool {
	return a.logger.Trace().Enabled()
}

// send authenticates and sends req. A 2xx response is returned open and the caller must close its body;
// any other response becomes an error and is closed.
func (a *API) send(req *http.Request, tracing bool) (*http.Response, error) {
	req.Header.Add("Accept", "application/json, */*")

	// only auth if we can auth
	if (a.username != "") || (a.token != "") {
		a.Auth(req)
	}
	if tracing {
		a.traceRequest(req)
	}

	resp, err := a.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if tracing {
		a.logger.Trace().Int("status_code", resp.StatusCode).Msg("received HTTP response")
	}
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}
	defer resp.Body.Close()
	return nil, responseError(resp)
}

func hasNoContent(resp *http.Response) bool {
	return resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusResetContent
}

// Request implements the basic Request function
func (a *API) Request(req *http.Request) ([]byte, error) {
	tracing := a.traceEnabled()
	resp, err := a.send(req, tracing)
	if err != nil {
		return nil, fmt.Errorf("send %s request: %w", req.Method, err)
	}
	defer resp.Body.Close()
	if hasNoContent(resp) {
		return nil, nil
	}
	res, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}
	if tracing {
		a.traceResponse(resp, res)
	}
	return res, nil
}

// requestJSON sends req and decodes the JSON response into out. Without trace
// logging the body is decoded straight from the connection, so large results
// are never held as raw bytes next to the decoded value. An empty response
// is reported with errEmptyResponse.
func (a *API) requestJSON(req *http.Request, out any) error {
	tracing := a.traceEnabled()
	resp, err := a.send(req, tracing)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if hasNoContent(resp) {
		return errEmptyResponse
	}
	if tracing {
		res, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return fmt.Errorf("read response body: %w", readErr)
		}
		a.traceResponse(resp, res)
		if len(res) == 0 {
			return errEmptyResponse
		}
		err = json.Unmarshal(res, out)
	} else {
		err = json.NewDecoder(resp.Body).Decode(out)
		// The decoder reports io.EOF only when the body holds no JSON value at all.
		if errors.Is(err, io.EOF) {
			return errEmptyResponse
		}
	}
	if err != nil {
		return fmt.Errorf("decode JSON response: %w", err)
	}
	return nil
}

// traceRequest dumps the request at trace level without credentials.
func (a *API) traceRequest(req *http.Request) {
	dumpReq := req.Clone(req.Context())
	dumpReq.Header.Del("Authorization")
	dumpReq.Header.Del("Proxy-Authorization")
	dumpReq.Header.Del("Cookie")
	requestDump, err := httputil.DumpRequest(dumpReq, isTextContentType(req.Header.Get("Content-Type")))
	// DumpRequest can replace the body after reading it.
	req.Body = dumpReq.Body
	if err != nil {
		a.logger.Trace().Err(err).Msg("Failed to dump request")
		return
	}
	a.logger.Trace().Bytes("request", requestDump).Msg("HTTP request dump")
}

// traceResponse logs text bodies at trace level and only the size of binary ones.
func (a *API) traceResponse(resp *http.Response, body []byte) {
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(body)
	}
	if isTextContentType(contentType) {
		event := a.logger.Trace()
		if len(body) > traceBodyLimit {
			event.Int("bytes", len(body)).Bool("truncated", true)
			body = body[:traceBodyLimit]
		}
		event.Bytes("body", body).Msg("HTTP response body")
		return
	}
	a.logger.Trace().Int("bytes", len(body)).Msg("Binary response body omitted")
}

// responseError builds a typed error from a non-2xx response with a bounded body snippet.
func responseError(resp *http.Response) error {
	const responseBodySnippetLimit = 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, responseBodySnippetLimit+1))
	if err != nil {
		return &APIError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       string(body),
			cause:      err,
		}
	}

	truncated := len(body) > responseBodySnippetLimit
	if truncated {
		body = body[:responseBodySnippetLimit]
	}
	return &APIError{
		StatusCode:    resp.StatusCode,
		Status:        resp.Status,
		Body:          string(body),
		bodyTruncated: truncated,
	}
}

func isTextContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return strings.HasPrefix(mediaType, "text/") ||
		mediaType == "application/json" || strings.HasSuffix(mediaType, "+json") ||
		mediaType == "application/xml" || strings.HasSuffix(mediaType, "+xml") ||
		mediaType == "application/x-www-form-urlencoded"
}

// SendContentRequest sends content related requests
// this function is used for getting, updating and deleting content
func (a *API) SendContentRequest(ctx context.Context, ep *url.URL, method string, c *Content) (*Content, error) {

	var body io.Reader
	if c != nil {
		js, err := json.Marshal(c)
		if err != nil {
			return nil, fmt.Errorf("encode content request body: %w", err)
		}
		body = bytes.NewReader(js)
	}

	req, err := http.NewRequestWithContext(ctx, method, ep.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create %s content request for %q: %w", method, ep.EscapedPath(), err)
	}

	if body != nil {
		req.Header.Add("Content-Type", "application/json")
	}

	var content Content
	if err := a.requestJSON(req, &content); err != nil && !errors.Is(err, errEmptyResponse) {
		return nil, fmt.Errorf("request content (%s %q): %w", method, ep.EscapedPath(), err)
	}
	return &content, nil
}

// SendSearchRequest sends search related requests
func (a *API) SendSearchRequest(ctx context.Context, ep *url.URL, method string) (*Search, error) {

	req, err := http.NewRequestWithContext(ctx, method, ep.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create %s search request for %q: %w", method, ep.EscapedPath(), err)
	}

	var search Search
	if err := a.requestJSON(req, &search); err != nil {
		return nil, fmt.Errorf("request search results (%s %q): %w", method, ep.EscapedPath(), err)
	}
	return &search, nil
}
