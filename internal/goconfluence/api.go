package goconfluence

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/rs/zerolog"
)

// API is the main api data structure
type API struct {
	BaseURL         *url.URL
	Subpath         string
	Client          *http.Client
	username, token string
	logger          zerolog.Logger
}

// SetLogger configures the logger used for HTTP trace logging.
func (a *API) SetLogger(logger zerolog.Logger) {
	a.logger = logger
}

// Logger returns the logger configured on the API client.
func (a *API) Logger() zerolog.Logger {
	return a.logger
}

func (a *API) getEndpoint(path string) (*url.URL, error) {
	ep, err := url.ParseRequestURI(a.BaseURL.String() + a.Subpath + path)
	if err != nil {
		return nil, fmt.Errorf("build Confluence endpoint for %q: %w", path, err)
	}
	return ep, nil
}
