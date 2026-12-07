package converter

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"conf2md/internal/config"
	"conf2md/internal/confluence"
	"conf2md/internal/goconfluence"
	"conf2md/internal/mkdocs"
)

// Crawler holds the dependencies shared by a Confluence export.
type Crawler struct {
	source      PageSource
	renderer    MarkdownRenderer
	output      OutputWriter
	pages       *pageExporter
	attachments *attachmentExporter
	options     exportOptions
	logger      zerolog.Logger
	ctx         context.Context
}

type exportOptions struct {
	page           string
	space          string
	outputDir      string
	markdown       string
	debugLevel     string
	exportChildren bool
}

func newExportOptions(args *config.CmdLineArgs) exportOptions {
	return exportOptions{
		page:           args.Page,
		space:          args.Space,
		outputDir:      args.OutputDir,
		markdown:       args.Markdown,
		debugLevel:     args.DebugLevel,
		exportChildren: args.ExportChildren,
	}
}

func newCrawler(api *goconfluence.API, args *config.CmdLineArgs, ctx context.Context) *Crawler {
	source := &confluencePageSource{api: api}
	return newCrawlerWithDependencies(
		source,
		markdownRenderer{},
		filesystemOutputWriter{},
		args,
		ctx,
	)
}

func newCrawlerWithDependencies(source PageSource, renderer MarkdownRenderer, output OutputWriter, args *config.CmdLineArgs, ctx context.Context) *Crawler {
	logger := log.With().Str("component", "crawler").Logger()
	options := newExportOptions(args)
	crawler := &Crawler{
		source:   source,
		renderer: renderer,
		output:   output,
		options:  options,
		logger:   logger,
		ctx:      ctx,
	}
	crawler.pages = newPageExporter(options, renderer, output, logger)
	crawler.attachments = newAttachmentExporter(ctx, options, source, output, logger)
	return crawler
}

func convertConfluence(ctx context.Context, args *config.CmdLineArgs, mkDoc *mkdocs.MkDoc) error {
	api, err := confluence.NewConfluenceAPI(args)
	if err != nil {
		return fmt.Errorf("creating Confluence API: %w", err)
	}
	crawler := newCrawler(api, args, ctx)
	pageID, err := crawler.retrievePageID()
	if err != nil {
		return err
	}
	return crawler.crawlConfluence(0, "docs", pageID, "", mkDoc)
}

func (c *Crawler) retrievePageID() (string, error) {
	if c.options.space == "" {
		return c.options.page, nil
	}
	pageID, err := c.source.ResolvePageID(c.ctx, c.options.space, c.options.page)
	if err != nil {
		return "", err
	}
	c.logger.Info().Str("page_id", pageID).Msgf("found page ID for title '%s' in space '%s'", c.options.page, c.options.space)
	return pageID, nil
}

func (c *Crawler) crawlConfluence(level int, outputDir string, pageID string, pageName string, mkDoc *mkdocs.MkDoc) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	var failures []error
	content, err := c.source.GetPage(c.ctx, pageID, c.options.exportChildren)
	if err != nil {
		return err
	}
	if c.options.debugLevel != "" {
		jsonFile := filepath.Join(c.options.outputDir, "json", pageID+".json")
		if err := c.output.WriteJSONFile(jsonFile, content); err != nil {
			c.logger.Error().Err(err).Msgf("failed to write page '%s' JSON to '%s'", pageID, jsonFile)
		}

	}
	children := content.Children.Page
	outputDir, filename := pageOutputLocation(content, children, level, outputDir, pageName)
	c.logger.Info().Str("page_id", content.ID).Int("depth", level).Msgf("converting page %s", content.Title)
	if c.options.debugLevel != "" {
		c.logger.Debug().Msgf("source for page %s:\n%s", content.Title, content.Body.Storage.Value)
	}
	childMkDoc, err := c.convertAndWritePage(content, outputDir, filename, mkDoc)
	if err != nil {
		return err
	}

	if err := c.downloadAttachments(outputDir, content); err != nil {
		if ctxErr := c.ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		var partial *PartialSuccessError
		if errors.As(err, &partial) {
			failures = append(failures, partial.errors...)
		} else {
			return fmt.Errorf("downloading attachments for page '%s': %w", content.Title, err)
		}
	}
	// Only page metadata is needed for recursive child exports.
	content.Body = goconfluence.Body{}

	if c.options.exportChildren {
		if err := c.downloadChildren(level, outputDir, childMkDoc, content); err != nil {
			if ctxErr := c.ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			var partial *PartialSuccessError
			if errors.As(err, &partial) {
				failures = append(failures, partial.errors...)
			} else {
				return fmt.Errorf("downloading child pages for page '%s': %w", content.Title, err)
			}
		}
	}
	return partialSuccess(failures)
}

func (c *Crawler) downloadChildren(level int, outputDir string, mkDoc *mkdocs.MkDoc, content *goconfluence.Content) error {
	c.logger.Info().Str("page_id", content.ID).Msgf("checking child pages for page: %s", content.Title)
	children := content.Children.Page
	if children == nil {
		return nil
	}
	var failures []error
	childNames := uniqueChildPageNames(children.Results)
	for i, child := range children.Results {
		c.logger.Info().Str("page_id", child.ID).Msgf("found child page: %s", child.Title)
		if err := c.crawlConfluence(level+1, outputDir, child.ID, childNames[i], mkDoc); err != nil {
			if ctxErr := c.ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			var partial *PartialSuccessError
			if errors.As(err, &partial) {
				failures = append(failures, partial.errors...)
				continue
			}
			return fmt.Errorf("crawling child page '%s': %w", child.Title, err)
		}
	}
	return partialSuccess(failures)
}
