package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/spf13/viper"

	"conf2md/internal/converter"
)

func TestExitCode(t *testing.T) {
	partial := fmt.Errorf("export: %w", converter.NewPartialSuccessError(errors.New("attachment failed")))
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"failure", errors.New("boom"), exitFailure},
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

func TestDebugFlagAcceptsLevelParameter(t *testing.T) {
	for _, name := range []string{"--debug", "-d"} {
		command := newRootCommand()
		if err := command.ParseFlags([]string{name, "trace"}); err != nil {
			t.Fatalf("ParseFlags(%q, trace) error = %v", name, err)
		}
		if got := command.Flags().Lookup("debug").Value.String(); got != "trace" {
			t.Errorf("debug flag value = %q, want trace", got)
		}
	}
}

func TestDebugFlagDefaultsToDebugWithoutLevel(t *testing.T) {
	for _, name := range []string{"--debug", "-d"} {
		command := newRootCommand()
		if err := command.ParseFlags(defaultDebugLevel([]string{name})); err != nil {
			t.Fatalf("ParseFlags(%q) error = %v", name, err)
		}
		if got := command.Flags().Lookup("debug").Value.String(); got != "debug" {
			t.Errorf("debug flag value = %q, want debug", got)
		}
	}
}

func TestDefaultDebugLevelPreservesExplicitLevel(t *testing.T) {
	args := []string{"-d", "trace"}
	if got := defaultDebugLevel(args); len(got) != len(args) || got[0] != "-d" || got[1] != "trace" {
		t.Errorf("defaultDebugLevel(%v) = %v, want unchanged args", args, got)
	}
}
