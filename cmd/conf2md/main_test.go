package main

import (
	"bytes"
	"errors"
	"fmt"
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
		{"usage", asUsageError(errors.New("page is required")), exitUsage},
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

func TestUsageErrorsReturnUsageExitCodeWithoutPrintingHelp(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "unknown flag", args: []string{"--unknown"}, want: "unknown flag"},
		{name: "missing page", args: []string{"--local", "--page", ""}, want: "page is required"},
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
			if stdout.Len() != 0 || stderr.Len() != 0 {
				t.Errorf("usage error printed output: stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
		})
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
		"(env: CONF2MD_CHILDREN) (default true)",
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

func TestResolveArgsTrimsTrailingSlashesFromURL(t *testing.T) {
	settings := viper.New()
	settings.Set("url", "https://confluence.example.com/wiki///")

	if got, want := resolveArgs(settings).ConfluenceURL, "https://confluence.example.com/wiki"; got != want {
		t.Errorf("ConfluenceURL = %q, want %q", got, want)
	}
}

func TestResolveArgsReadsAPIEndpoint(t *testing.T) {
	settings := viper.New()
	settings.Set("api", "/custom/rest/api")

	if got, want := resolveArgs(settings).ConfluenceAPI, "/custom/rest/api"; got != want {
		t.Errorf("ConfluenceAPI = %q, want %q", got, want)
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

func TestResolveArgsReadsLogLevelAndDumpJSON(t *testing.T) {
	settings := viper.New()
	settings.Set("log-level", "warn")
	settings.Set("dump-json", true)

	args := resolveArgs(settings)
	if args.LogLevel != "warn" || !args.DumpJSON {
		t.Errorf("resolveArgs() log level/dump JSON = %q/%t, want warn/true", args.LogLevel, args.DumpJSON)
	}
}

func TestInvalidLogLevelIsUsageError(t *testing.T) {
	logger := zerolog.Nop()
	command := newRootCommand(&logger)
	command.SetArgs([]string{"--local", "--page", "", "--log-level", "verbose"})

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
}
