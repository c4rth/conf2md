package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/c4rth/conf2md/internal/flavor"
)

// Settings holds the resolved options after layering flags, environment variables,
// the config file, and defaults.
type Settings struct {
	URL           string
	Cloud         string
	Token         string
	OutputDir     string
	ConfluenceAPI string
	Recursive     bool
	Markdown      string
	LogLevel      string
	DumpJSON      bool
	Timeout       time.Duration
	Concurrency   int
}

// ExportTarget identifies the remote page, or the input file in local mode.
type ExportTarget struct {
	BaseURL string
	Space   string
	Page    string
	Local   bool
}

var pageURLPath = regexp.MustCompile(`^((?:/[^/]+)*?)/spaces/([^/]+)/pages/([0-9]+)(?:/|$)`)

// ResolveTarget validates the configured options and resolves the export input.
func (s *Settings) ResolveTarget() (ExportTarget, error) {
	if _, err := flavor.Parse(s.Markdown); err != nil {
		return ExportTarget{}, err
	}
	input := strings.TrimSpace(s.URL)
	if input == "" {
		return ExportTarget{}, errors.New("url is required")
	}
	if s.Timeout < 0 {
		return ExportTarget{}, errors.New("timeout must not be negative")
	}
	if s.Concurrency < 1 {
		return ExportTarget{}, fmt.Errorf("concurrency must be at least 1, got %d", s.Concurrency)
	}
	if !strings.HasPrefix(strings.ToLower(input), "http") {
		return ExportTarget{Page: s.URL, Local: true}, nil
	}

	u, err := url.Parse(input)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return ExportTarget{}, errors.New("url must be an absolute HTTP(S) Confluence page URL without credentials")
	}
	match := pageURLPath.FindStringSubmatch(u.Path)
	if match == nil {
		return ExportTarget{}, errors.New("url must contain /spaces/<space>/pages/<numeric-page-id>")
	}
	base := url.URL{Scheme: u.Scheme, Host: u.Host, Path: match[1]}
	if cloudEndpoint := strings.TrimSpace(s.Cloud); cloudEndpoint != "" {
		cloudURL, err := url.Parse(cloudEndpoint)
		if err != nil || (cloudURL.Scheme != "https" && cloudURL.Scheme != "http") ||
			cloudURL.Hostname() == "" || cloudURL.User != nil ||
			cloudURL.RawQuery != "" || cloudURL.ForceQuery || cloudURL.Fragment != "" {
			return ExportTarget{}, errors.New("cloud must be an absolute HTTP(S) API endpoint without credentials, query, or fragment")
		}
		cloudURL.Path = strings.TrimRight(cloudURL.Path, "/") + "/wiki"
		cloudURL.RawPath = ""
		base = *cloudURL
	}
	return ExportTarget{BaseURL: base.String(), Space: match[2], Page: match[3]}, nil
}
