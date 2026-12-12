package exporter

import (
	"context"
	"fmt"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/flavor"
	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/tableplugin"
)

func newConfluenceConverter(plugin converter.Plugin, logger zerolog.Logger) *converter.Converter {
	return converter.NewConverter(
		converter.WithPlugins(
			plugin,
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(
				commonmark.WithEmDelimiter("_"),
				commonmark.WithStrongDelimiter("**"),
				commonmark.WithBulletListMarker("-"),
			),
			tableplugin.New(
				tableplugin.WithLogger(logger),
				tableplugin.WithNewlineBehavior(tableplugin.NewlineBehaviorPreserve),
				tableplugin.WithCellPaddingBehavior(tableplugin.CellPaddingBehaviorMinimal),
			),
		),
	)
}

func convertContent(ctx context.Context, content, flavorName string, logger zerolog.Logger) ([]byte, error) {
	result, err := renderConfluencePage(ctx, &goconfluence.Content{
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: content}},
	}, renderOptions{flavorName: flavorName, logger: logger})
	return result.Markdown, err
}

type renderOptions struct {
	flavorName   string
	resolver     *confluenceplugin.Resolver
	defaultSpace string
	logger       zerolog.Logger
}

func renderConfluencePage(ctx context.Context, page *goconfluence.Content, options renderOptions) (RenderResult, error) {
	if err := ctx.Err(); err != nil {
		return RenderResult{}, err
	}
	markdownFlavor, err := flavor.Parse(options.flavorName)
	if err != nil {
		return RenderResult{}, err
	}
	plugin := confluenceplugin.New(markdownFlavor,
		confluenceplugin.WithLogger(options.logger),
		confluenceplugin.WithRemoteMacros(options.resolver, page, options.defaultSpace))
	conv := newConfluenceConverter(plugin, options.logger)
	doc, err := confluenceplugin.ParseStorage(page.Body.Storage.Value)
	if err != nil {
		return RenderResult{}, fmt.Errorf("parse HTML: %w", err)
	}
	// Scan before converting so the references come from the untouched tree.
	gliffy := map[string][]confluenceplugin.GliffyReference{
		page.ID: confluenceplugin.GliffyReferences(doc, page.ID),
	}
	markdown, err := conv.ConvertNode(doc, converter.WithContext(ctx))
	if err != nil {
		return RenderResult{}, fmt.Errorf("convert HTML to Markdown: %w", err)
	}
	if err := plugin.Err(); err != nil {
		return RenderResult{}, fmt.Errorf("render Confluence macro: %w", err)
	}
	referenced := plugin.ReferencedPages()
	for _, included := range referenced {
		references, err := options.resolver.GliffyReferences(included)
		if err != nil {
			return RenderResult{}, fmt.Errorf("scan Gliffy references of included page: %w", err)
		}
		gliffy[included.ID] = references
	}
	return RenderResult{Markdown: markdown, ReferencedPages: referenced, GliffyReferences: gliffy}, nil
}
