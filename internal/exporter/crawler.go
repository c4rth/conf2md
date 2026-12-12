package exporter

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/mkdocs"
)

// crawler holds the dependencies shared by a Confluence export.
type crawler struct {
	source      PageSource
	renderer    MarkdownRenderer
	output      OutputWriter
	pages       *pageExporter
	slots       chan struct{}
	attachments *attachmentExporter
	options     ExportOptions
	logger      zerolog.Logger
}

func newCrawlerWithOutput(source PageSource, options ExportOptions, output OutputWriter) *crawler {
	renderer := markdownRenderer{
		resolver:     confluenceplugin.NewResolver(source),
		defaultSpace: options.Space,
		logger:       options.Logger.With().Str("component", "renderer").Logger(),
	}
	return newCrawlerWithDependencies(source, renderer, output, options)
}

func newCrawlerWithDependencies(source PageSource, renderer MarkdownRenderer, output OutputWriter, options ExportOptions) *crawler {
	logger := options.Logger.With().Str("component", "crawler").Logger()
	crawler := &crawler{
		source:   source,
		renderer: renderer,
		output:   output,
		options:  options,
		logger:   logger,
	}
	if workers := options.workers(); workers > 1 {
		crawler.slots = make(chan struct{}, workers)
	}
	crawler.pages = newPageExporter(options, renderer, output, logger)
	crawler.attachments = newAttachmentExporter(options, source, output, logger)
	return crawler
}

func convertConfluence(ctx context.Context, options ExportOptions, source PageSource, output OutputWriter, mkDoc *mkdocs.Node) error {
	if source == nil {
		return errors.New("confluence page source is required")
	}
	crawler := newCrawlerWithOutput(source, options, output)
	pageID, err := crawler.retrievePageID(ctx)
	if err != nil {
		return err
	}
	return crawler.crawlConfluence(ctx, pageRequest{
		level:     0,
		outputDir: "docs",
		pageID:    pageID,
		mkDoc:     mkDoc,
	})
}

func (c *crawler) retrievePageID(ctx context.Context) (string, error) {
	if c.options.Space == "" || isNumericPageID(c.options.Page) {
		return c.options.Page, nil
	}
	pageTitle := strings.ReplaceAll(c.options.Page, "+", " ")
	pageID, err := c.source.ResolvePageID(ctx, c.options.Space, pageTitle)
	if err != nil {
		return "", err
	}
	c.logger.Info().Str("page_id", pageID).Str("title", pageTitle).Str("space", c.options.Space).Msg("found page ID")
	return pageID, nil
}

func isNumericPageID(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// exportedPage is what a finished page export leaves for its children.
type exportedPage struct {
	content    *goconfluence.Content
	mkDoc      *mkdocs.Node
	outputDir  string
	referenced []string
}

type pageRequest struct {
	level     int
	outputDir string
	pageID    string
	pageName  string
	mkDoc     *mkdocs.Node
}

// acquire takes one of the shared page-export slots. The slot is only held while a page itself is
// exported and never while waiting for its children, so deep trees cannot deadlock.
func (c *crawler) acquire(ctx context.Context) (release func(), err error) {
	if c.slots == nil {
		return func() {}, nil
	}
	select {
	case c.slots <- struct{}{}:
		return func() { <-c.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *crawler) crawlConfluence(ctx context.Context, request pageRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var failures failureCollector
	release, err := c.acquire(ctx)
	if err != nil {
		return err
	}
	page, err := c.exportPage(ctx, request, &failures)
	release()
	// Included pages are only needed until this page's subtree is finished.
	if releaser, ok := c.renderer.(pageReleaser); ok {
		defer releaser.Release(page.referenced...)
	}
	if err != nil {
		return err
	}

	if c.options.ExportChildren {
		err := failures.tolerate(ctx, c.downloadChildren(ctx, request.level, page.outputDir, page.mkDoc, page.content))
		if err != nil {
			return fmt.Errorf("download child pages for page %q: %w", page.content.Title, err)
		}
	}
	return failures.err()
}

// exportPage fetches, converts and writes one page and downloads its attachments. The returned
// page lists the referenced pages even when an error occurs.
func (c *crawler) exportPage(ctx context.Context, request pageRequest, failures *failureCollector) (exportedPage, error) {
	content, err := c.source.GetPage(ctx, request.pageID, c.options.ExportChildren)
	if err != nil {
		return exportedPage{}, err
	}
	if c.options.DumpJSON {
		jsonFile := filepath.Join(c.options.OutputDir, "json", request.pageID+".json")
		if err := c.output.WriteJSONFile(jsonFile, content); err != nil {
			c.logger.Error().Err(err).Str("page_id", request.pageID).Str("file", jsonFile).Msg("failed to write page JSON")
		}

	}
	var children *goconfluence.Search
	if content.Children != nil {
		children = content.Children.Page
	}
	outputDir, filename := pageOutputLocation(content, children, request.level, request.outputDir, request.pageName)
	c.logger.Info().Str("page_id", content.ID).Int("depth", request.level).Str("title", content.Title).Msg("converting page")
	c.logger.Debug().Str("title", content.Title).Str("source", content.Body.Storage.Value).Msg("page source")
	childMkDoc, rendered, err := c.pages.convertAndWritePage(ctx, content, outputDir, filename, request.mkDoc)
	if err != nil {
		return exportedPage{}, err
	}

	page := exportedPage{content: content, mkDoc: childMkDoc, outputDir: outputDir}
	for _, referenced := range rendered.ReferencedPages {
		page.referenced = append(page.referenced, referenced.ID)
	}
	for _, attachmentPage := range append([]*goconfluence.Content{content}, rendered.ReferencedPages...) {
		err := failures.tolerate(ctx, c.attachments.downloadAttachments(ctx, outputDir, attachmentPage, rendered.GliffyReferences[attachmentPage.ID]))
		if err != nil {
			return page, fmt.Errorf("download attachments for page %q: %w", attachmentPage.Title, err)
		}
	}
	// Only page metadata is needed for recursive child exports.
	content.Body = goconfluence.Body{}
	return page, nil
}

func (c *crawler) downloadChildren(ctx context.Context, level int, outputDir string, mkDoc *mkdocs.Node, content *goconfluence.Content) error {
	c.logger.Info().Str("page_id", content.ID).Str("title", content.Title).Msg("checking child pages")
	if content.Children == nil {
		return nil
	}
	children := content.Children.Page
	if children == nil {
		return nil
	}
	childNames := uniqueChildPageNames(children.Results)
	// Every child attaches its navigation node to its own holder, which are merged in page order
	// afterwards so concurrent crawling keeps the navigation stable.
	holders := make([]*mkdocs.Node, len(children.Results))
	for i := range holders {
		holders[i] = mkdocs.New("", "")
	}
	defer func() {
		for _, holder := range holders {
			for _, node := range holder.Children {
				mkDoc.AddChild(node)
			}
		}
	}()

	crawl := func(ctx context.Context, i int) error {
		child := children.Results[i]
		c.logger.Info().Str("page_id", child.ID).Str("title", child.Title).Msg("found child page")
		return c.crawlConfluence(ctx, pageRequest{
			level:     level + 1,
			outputDir: outputDir,
			pageID:    child.ID,
			pageName:  childNames[i],
			mkDoc:     holders[i],
		})
	}

	var failures failureCollector
	if c.slots == nil || len(children.Results) < 2 {
		for i, child := range children.Results {
			if err := failures.tolerate(ctx, crawl(ctx, i)); err != nil {
				return fmt.Errorf("crawl child page %q: %w", child.Title, err)
			}
		}
		return failures.err()
	}

	results := make([]error, len(children.Results))
	crawlCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	for i := range children.Results {
		wg.Go(func() {
			err := crawl(crawlCtx, i)
			_, isPartialSuccess := errors.AsType[*PartialSuccessError](err)
			if err != nil && !isPartialSuccess {
				cancel()
			}
			results[i] = err
		})
	}
	wg.Wait()

	// Report the first real failure; errors caused by cancelling the siblings are not.
	for i, err := range results {
		if err == nil {
			continue
		}
		if ctx.Err() == nil && errors.Is(err, context.Canceled) {
			continue
		}
		if err := failures.tolerate(ctx, err); err != nil {
			return fmt.Errorf("crawl child page %q: %w", children.Results[i].Title, err)
		}
	}
	return failures.err()
}
