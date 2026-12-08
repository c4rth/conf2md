package converter

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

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
	options     ExportOptions
	logger      zerolog.Logger
	ctx         context.Context
}

func newCrawler(source PageSource, options ExportOptions, ctx context.Context) *Crawler {
	return newCrawlerWithDependencies(source, markdownRenderer{}, filesystemOutputWriter{}, options, ctx)
}

func newCrawlerWithDependencies(source PageSource, renderer MarkdownRenderer, output OutputWriter, options ExportOptions, ctx context.Context) *Crawler {
	logger := log.With().Str("component", "crawler").Logger()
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

func convertConfluence(ctx context.Context, options ExportOptions, source PageSource, mkDoc *mkdocs.MkDoc) error {
	if source == nil {
		return fmt.Errorf("Confluence page source is required")
	}
	crawler := newCrawler(source, options, ctx)
	pageID, err := crawler.retrievePageID()
	if err != nil {
		return err
	}
	return crawler.crawlConfluence(0, "docs", pageID, "", mkDoc)
}

func (c *Crawler) retrievePageID() (string, error) {
	if c.options.Space == "" {
		return c.options.Page, nil
	}
	pageID, err := c.source.ResolvePageID(c.ctx, c.options.Space, c.options.Page)
	if err != nil {
		return "", err
	}
	c.logger.Info().Str("page_id", pageID).Msgf("found page ID for title '%s' in space '%s'", c.options.Page, c.options.Space)
	return pageID, nil
}

func (c *Crawler) crawlConfluence(level int, outputDir string, pageID string, pageName string, mkDoc *mkdocs.MkDoc) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	var failures []error
	content, err := c.source.GetPage(c.ctx, pageID, c.options.ExportChildren)
	if err != nil {
		return err
	}
	if c.options.Debug {
		jsonFile := filepath.Join(c.options.OutputDir, "json", pageID+".json")
		if err := c.output.WriteJSONFile(jsonFile, content); err != nil {
			c.logger.Error().Err(err).Msgf("failed to write page '%s' JSON to '%s'", pageID, jsonFile)
		}

	}
	children := content.Children.Page
	outputDir, filename := pageOutputLocation(content, children, level, outputDir, pageName)
	c.logger.Info().Str("page_id", content.ID).Int("depth", level).Msgf("converting page %s", content.Title)
	if c.options.Debug {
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

	if c.options.ExportChildren {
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
