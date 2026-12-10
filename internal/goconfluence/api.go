package goconfluence

import (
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
	return url.ParseRequestURI(a.BaseURL.String() + a.Subpath + path)
}
