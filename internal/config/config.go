package config

import (
	"fmt"
	"strings"
	"time"

	"conf2md/internal/flavor"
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
	DebugLevel     string
	Timeout        time.Duration
	Concurrency    int
}

// Validate checks that the arguments form a consistent export request.
func (args *CmdLineArgs) Validate() error {
	if err := args.ValidateDebugLevel(); err != nil {
		return err
	}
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

// ValidateDebugLevel checks that the debug level is a known log level.
func (args *CmdLineArgs) ValidateDebugLevel() error {
	if args.DebugLevel != "" && args.DebugLevel != "debug" && args.DebugLevel != "trace" {
		return fmt.Errorf("debug level must be 'debug' or 'trace', got %q", args.DebugLevel)
	}
	return nil
}

// NormalizeDebugLevel returns the canonical spelling of a debug level.
func NormalizeDebugLevel(level string) string {
	level = strings.ToLower(strings.TrimSpace(level))
	switch level {
	case "true":
		return "debug"
	case "false":
		return ""
	default:
		return level
	}
}
