package config

import (
	"fmt"
	"time"

	"github.com/c4rth/conf2md/internal/flavor"
)

// Supported Markdown flavors.
const (
	MarkdownPymdownx = flavor.MarkdownPymdownx
	MarkdownGFM      = flavor.MarkdownGFM
)

// CmdLineArgs holds the command-line options after configuration layering.
type CmdLineArgs struct {
	Space          string
	Page           string
	Token          string
	OutputDir      string
	ConfluenceURL  string
	ConfluenceAPI  string
	ExportChildren bool
	Local          bool
	Markdown       string
	LogLevel       string
	DumpJSON       bool
	Timeout        time.Duration
	Concurrency    int
}

// Validate checks that the arguments form a consistent export request.
func (args *CmdLineArgs) Validate() error {
	if args.Markdown != "" && args.Markdown != MarkdownPymdownx && args.Markdown != MarkdownGFM {
		return fmt.Errorf("markdown must be '%s' or '%s', got %q", MarkdownPymdownx, MarkdownGFM, args.Markdown)
	}
	if args.Page == "" {
		return fmt.Errorf("page is required")
	}
	if !args.Local && args.ConfluenceURL == "" {
		return fmt.Errorf("confluence URL is required in non-local mode")
	}
	if args.Timeout < 0 {
		return fmt.Errorf("timeout must not be negative")
	}
	if args.Concurrency < 1 {
		return fmt.Errorf("concurrency must be at least 1, got %d", args.Concurrency)
	}
	return nil
}
