package exporter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/flavor"
	"github.com/c4rth/conf2md/internal/mkdocs"
	"github.com/c4rth/conf2md/internal/storage"
)

// ExportOptions contains the choices that affect a Markdown export.
type ExportOptions struct {
	Page           string
	Space          string
	OutputDir      string
	Markdown       string
	DumpJSON       bool
	ExportChildren bool
	Local          bool
	// Concurrency bounds parallel page crawls and attachment downloads per page; values below 1 mean one at a time.
	Concurrency int
	Logger      zerolog.Logger
}

func (o ExportOptions) workers() int {
	return max(o.Concurrency, 1)
}

// ConvertConfluenceToMarkdown exports a page tree to Markdown files and returns a PartialSuccessError when some items failed.
func ConvertConfluenceToMarkdown(ctx context.Context, options ExportOptions, source PageSource) error {
	return convertToMarkdown(ctx, options, source, storage.FileSystem{})
}

var _ OutputWriter = storage.FileSystem{}

func convertToMarkdown(ctx context.Context, options ExportOptions, source PageSource, output OutputWriter) error {
	if _, err := flavor.Parse(options.Markdown); err != nil {
		return err
	}
	logger := options.Logger
	start := time.Now()
	defer func() {
		logger.Info().Str("elapsed", fmt.Sprintf("%.2fs", time.Since(start).Seconds())).Msg("conversion completed")
	}()
	mkDoc := mkdocs.New("root", "root")
	if err := output.RemoveDir(options.OutputDir, "docs"); err != nil {
		return fmt.Errorf("remove previous docs directory: %w", err)
	}
	var conversionErr error
	if options.Local {
		logger.Info().Str("file", options.Page).Msg("converting local file")
		conversionErr = convertLocal(ctx, options, output, mkDoc)
	} else {
		conversionErr = convertConfluence(ctx, options, source, output, mkDoc)
	}
	if conversionErr != nil {
		if _, ok := errors.AsType[*PartialSuccessError](conversionErr); !ok {
			return conversionErr
		}
	}
	mkDocsYaml, err := mkDoc.Generate()
	if err != nil {
		return fmt.Errorf("generate MkDocs configuration: %w", err)
	}
	mkDocsFile := filepath.Join(options.OutputDir, "mkdocs.yml")
	if err := output.WriteFile(mkDocsFile, []byte(mkDocsYaml)); err != nil {
		return fmt.Errorf("write 'mkdocs.yml' to %q: %w", mkDocsFile, err)
	}
	logger.Info().Str("file", mkDocsFile).Msg("wrote mkdocs.yml")
	return conversionErr
}

func convertLocal(ctx context.Context, options ExportOptions, output OutputWriter, mkDoc *mkdocs.Node) error {
	logger := options.Logger
	fileFullPath := options.Page
	fileName := filepath.Base(fileFullPath)
	logger.Info().Str("file", fileFullPath).Msg("reading local file")
	content, err := os.ReadFile(fileFullPath)
	if err != nil {
		return fmt.Errorf("open file %q: %w", fileFullPath, err)
	}
	// convert
	md, err := convertContent(ctx, string(content), options.Markdown, logger.With().Str("component", "renderer").Logger())
	if err != nil {
		return fmt.Errorf("convert local file %q to Markdown: %w", fileFullPath, err)
	}
	// output file
	outFile := filepath.Join(options.OutputDir, "docs", "index.md")
	// mkdocs
	mkDoc.AddChild(mkdocs.New(
		fileName,
		"index.md",
	))
	// write output
	err = output.WriteFile(outFile, md)
	if err != nil {
		return fmt.Errorf("write Markdown file: %w", err)
	}
	logger.Info().Str("file", outFile).Msg("wrote markdown file")
	return nil
}
