package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/spf13/viper"

	"github.com/c4rth/conf2md/internal/confluence"
	"github.com/c4rth/conf2md/internal/exporter"
)

func TestExitCode(t *testing.T) {
	partial := fmt.Errorf("export: %w", exporter.NewPartialSuccessError(errors.New("attachment failed")))
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"failure", errors.New("boom"), exitFailure},
		{"usage", asUsageError(errors.New("url is required")), exitUsage},
		{"partial", partial, exitPartial},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := exitCode(tt.err); got != tt.want {
				t.Errorf("exitCode(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}

func TestLogExecutionErrorUsesInjectedLogger(t *testing.T) {
	var output bytes.Buffer
	logger := zerolog.New(&output)

	logExecutionError(logger, errors.New("boom"))

	if !strings.Contains(output.String(), "boom") {
		t.Errorf("logExecutionError() output = %q, want logged error", output.String())
	}
}

func TestUsageErrorsShowHelp(t *testing.T) {
	t.Chdir(t.TempDir())
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "unknown flag", args: []string{"--unknown"}, want: "unknown flag"},
		{name: "removed children flag", args: []string{"--children"}, want: "unknown flag"},
		{name: "removed local flag", args: []string{"--local"}, want: "unknown flag"},
		{name: "missing URL", args: []string{"--url", ""}, want: "url is required"},
		{name: "base URL only", args: []string{"--url", "https://wiki.example.org"}, want: "/spaces/<space>/pages/"},
		{name: "removed space flag", args: []string{"--space", "DOCS"}, want: "unknown flag"},
		{name: "removed page flag", args: []string{"--page", "123"}, want: "unknown flag"},
		{name: "unknown command", args: []string{"unknown"}, want: "unknown command"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := zerolog.Nop()
			command := newRootCommand(&logger)
			var stdout, stderr bytes.Buffer
			command.SetOut(&stdout)
			command.SetErr(&stderr)
			command.SetArgs(tt.args)

			err := command.Execute()
			if err == nil {
				t.Fatal("Execute() returned no error")
			}
			if got := exitCode(err); got != exitUsage {
				t.Errorf("exitCode(Execute()) = %d, want %d", got, exitUsage)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Execute() error = %q, want it to contain %q", err, tt.want)
			}
			if !strings.Contains(stdout.String(), "Usage:") || !strings.Contains(stdout.String(), "--url") {
				t.Errorf("usage error did not print help: stdout=%q", stdout.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("usage error printed to stderr: %q", stderr.String())
			}
		})
	}
}

func TestNoArgumentsShowHelp(t *testing.T) {
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs(nil)

	if err := command.Execute(); err != nil {
		t.Fatalf("Execute() error = %v, want help without an error", err)
	}
	if !strings.Contains(output.String(), "Usage:") || !strings.Contains(output.String(), "--url") {
		t.Errorf("Execute() output = %q, want command help", output.String())
	}
}

func TestHelpShowsFlagDefaultsOnce(t *testing.T) {
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	var output bytes.Buffer
	command.SetOut(&output)
	if err := command.Help(); err != nil {
		t.Fatal(err)
	}

	help := output.String()
	for _, expected := range []string{
		"(env: CONF2MD_OUTPUT) (default \"output\")",
		"(env: CONF2MD_API) (default \"/rest/api\")",
		"(env: CONF2MD_RECURSIVE) (default true)",
		"(env: CONF2MD_CONCURRENCY) (default 4)",
		"(env: CONF2MD_MARKDOWN) (default \"pymdownx\")",
		"(env: CONF2MD_TIMEOUT) (default " + confluence.DefaultTimeout.String() + ")",
		"(env: CONF2MD_LOG_LEVEL) (default \"info\")",
	} {
		if !strings.Contains(help, expected) {
			t.Errorf("help does not contain %q", expected)
		}
	}
	if !strings.Contains(help, "--dump-json") || !strings.Contains(help, "env: CONF2MD_DUMP_JSON") {
		t.Error("help does not describe the dump-json flag and environment variable")
	}
	if strings.Contains(help, "(default:") {
		t.Error("help contains a hand-written default in a flag description")
	}
}

func TestURLFlagExportsPageByID(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wiki/rest/api/content/12345" {
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"id":"12345","title":"Page","body":{"storage":{"value":"<p>From page 12345</p>"}},"children":{"attachment":{"results":[]}}}`)
	}))
	defer server.Close()
	t.Setenv("CONF2MD_URL", "https://wiki.example.org")
	t.Setenv("CONF2MD_TOKEN", "")
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	output := t.TempDir()
	command.SetArgs([]string{"-u", server.URL + "/wiki/spaces/DOCS/pages/12345/Getting+Started", "--output", output})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(output, "docs", "index.md"))
	if err != nil || string(data) != "From page 12345" {
		t.Errorf("exported Markdown = %q, %v", data, err)
	}
}

func TestLocalFileURLDoesNotRequireFlag(t *testing.T) {
	t.Chdir(t.TempDir())
	input := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(input, []byte("<p>Local page</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	command.SetArgs([]string{"--url", input, "--output", output})

	if err := command.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(output, "docs", "index.md"))
	if err != nil || string(data) != "Local page" {
		t.Errorf("exported Markdown = %q, %v", data, err)
	}
}

func TestCloudEndpointUsesSpaceAndPageFromURL(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ex/confluence/tenant-id/wiki/rest/api/content/12345" {
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"id":"12345","title":"Page","space":{"key":"DOCS"},"body":{"storage":{"value":"<p>From Cloud</p>"}},"children":{"attachment":{"results":[]}}}`)
	}))
	defer server.Close()

	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	output := t.TempDir()
	command.SetArgs([]string{
		"-c", server.URL + "/ex/confluence/tenant-id",
		"--url", "https://example.atlassian.net/wiki/spaces/DOCS/pages/12345/Getting+Started",
		"--output", output,
	})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(output, "docs", "index.md"))
	if err != nil || string(data) != "From Cloud" {
		t.Errorf("exported Markdown = %q, %v", data, err)
	}
}

func TestResolveSettingsReadsAPIEndpoint(t *testing.T) {
	settings := viper.New()
	settings.Set("api", "/custom/rest/api")

	if got, want := resolveSettings(settings).ConfluenceAPI, "/custom/rest/api"; got != want {
		t.Errorf("ConfluenceAPI = %q, want %q", got, want)
	}
}

func TestResolveSettingsReadsCloudEndpoint(t *testing.T) {
	settings := viper.New()
	settings.Set("cloud", "https://api.atlassian.com/ex/confluence/tenant-id")

	if got, want := resolveSettings(settings).Cloud, "https://api.atlassian.com/ex/confluence/tenant-id"; got != want {
		t.Errorf("Cloud = %q, want %q", got, want)
	}
}

func TestLogLevelAndDumpJSONFlagsAreIndependent(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantLevel    string
		wantDumpJSON string
	}{
		{name: "log level only", args: []string{"--log-level", "trace"}, wantLevel: "trace", wantDumpJSON: "false"},
		{name: "JSON only", args: []string{"--dump-json"}, wantLevel: "info", wantDumpJSON: "true"},
		{name: "both", args: []string{"--log-level", "error", "--dump-json"}, wantLevel: "error", wantDumpJSON: "true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := zerolog.Nop()
			command := newRootCommand(&logger)
			if err := command.ParseFlags(tt.args); err != nil {
				t.Fatal(err)
			}
			if got := command.Flags().Lookup("log-level").Value.String(); got != tt.wantLevel {
				t.Errorf("log-level = %q, want %q", got, tt.wantLevel)
			}
			if got := command.Flags().Lookup("dump-json").Value.String(); got != tt.wantDumpJSON {
				t.Errorf("dump-json = %q, want %q", got, tt.wantDumpJSON)
			}
		})
	}
}

func TestResolveSettingsReadsLogLevelAndDumpJSON(t *testing.T) {
	settings := viper.New()
	settings.Set("log-level", "warn")
	settings.Set("dump-json", true)

	got := resolveSettings(settings)
	if got.LogLevel != "warn" || !got.DumpJSON {
		t.Errorf("resolveSettings() log level/dump JSON = %q/%t, want warn/true", got.LogLevel, got.DumpJSON)
	}
}

func TestUnknownMarkdownFlavorFromEnvironmentIsUsageError(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CONF2MD_MARKDOWN", " HTML ")
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"--url", "page.html"})

	err := command.Execute()
	if got := exitCode(err); got != exitUsage || err == nil || !strings.Contains(err.Error(), `got "html"`) {
		t.Errorf("Execute() = %v (exit %d), want a usage error for the normalized flavor", err, got)
	}
	if !strings.Contains(output.String(), "Usage:") {
		t.Errorf("Execute() output = %q, want command help", output.String())
	}
}

func TestInvalidLogLevelIsUsageError(t *testing.T) {
	t.Chdir(t.TempDir())
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetArgs([]string{"--url", "page.html", "--log-level", "verbose"})

	err := command.Execute()
	if err == nil {
		t.Fatal("Execute() returned no error")
	}
	if _, ok := errors.AsType[*usageError](err); !ok {
		t.Errorf("Execute() error = %v, want usageError", err)
	}
	if got := exitCode(err); got != exitUsage {
		t.Errorf("exitCode(Execute()) = %d, want %d", got, exitUsage)
	}
	if !strings.Contains(output.String(), "Usage:") {
		t.Errorf("Execute() output = %q, want command help", output.String())
	}
}
