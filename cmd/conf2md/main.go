package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/exporter"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const (
	exitFailure = 1
	exitUsage   = 2
	// exitPartial means the export finished but some pages or attachments failed.
	exitPartial = 3
)

type usageError struct {
	err error
}

func (e *usageError) Error() string {
	return e.err.Error()
}

func (e *usageError) Unwrap() error {
	return e.err
}

func asUsageError(err error) error {
	if err == nil {
		return nil
	}
	return &usageError{err: err}
}

func main() {
	logger := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).With().Timestamp().Logger()
	err := run(&logger)
	logExecutionError(logger, err)
	os.Exit(exitCode(err))
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if _, ok := errors.AsType[*usageError](err); ok {
		return exitUsage
	}
	if _, ok := errors.AsType[*exporter.PartialSuccessError](err); ok {
		return exitPartial
	}
	return exitFailure
}

func logExecutionError(logger zerolog.Logger, err error) {
	if err == nil {
		return
	}
	if _, ok := errors.AsType[*usageError](err); ok {
		logger.Error().Err(err).Msg("invalid command usage")
		return
	}
	if partial, ok := errors.AsType[*exporter.PartialSuccessError](err); ok {
		failures := partial.Failures()
		for _, failure := range failures {
			logger.Error().Err(failure).Msg("export failure")
		}
		logger.Warn().Int("failures", len(failures)).Msg("conf2md finished with errors: the output is incomplete")
		return
	}
	logger.Error().Err(err).Msg("conf2md encountered an error")
}

func run(logger *zerolog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	command := newRootCommand(logger)
	command.SetArgs(os.Args[1:])
	return command.ExecuteContext(ctx)
}
