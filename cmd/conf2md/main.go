package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"conf2md/internal/converter"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const (
	exitFailure = 1
	// exitPartial means the export finished but some pages or attachments failed.
	exitPartial = 2
)

func main() {
	os.Exit(exitCode(run()))
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if partial, ok := errors.AsType[*converter.PartialSuccessError](err); ok {
		failures := partial.Failures()
		for _, failure := range failures {
			log.Error().Err(failure).Msg("export failure")
		}
		log.Warn().Int("failures", len(failures)).Msg("conf2md finished with errors: the output is incomplete")
		return exitPartial
	}
	log.Error().Err(err).Msg("conf2md encountered an error")
	return exitFailure
}

func run() error {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	command := newRootCommand()
	command.SetArgs(defaultDebugLevel(os.Args[1:]))
	return command.ExecuteContext(ctx)
}
