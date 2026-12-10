package converter

import (
	"context"
	"fmt"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/rs/zerolog"

	"conf2md/internal/confluenceplugin"
	"conf2md/internal/flavor"
	"conf2md/internal/goconfluence"
	"conf2md/internal/tableplugin"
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

// convertConfluenceToMarkdown converts to the default (pymdownx) flavor.
func convertConfluenceToMarkdown(content string) ([]byte, error) {
	return convertConfluenceToMarkdownFlavor(content, flavor.MarkdownPymdownx)
}

func convertConfluenceToMarkdownFlavor(content, flavorName string) ([]byte, error) {
	return convertContent(context.Background(), content, flavorName, zerolog.Nop())
}

func convertContent(ctx context.Context, content, flavorName string, logger zerolog.Logger) ([]byte, error) {
	result, err := renderConfluencePageWithLogger(ctx, &goconfluence.Content{
		Body: goconfluence.Body{Storage: goconfluence.Storage{Value: content}},
	}, flavorName, nil, "", logger)
	return result.Markdown, err
}

func renderConfluencePage(ctx context.Context, page *goconfluence.Content, flavorName string, resolver *confluenceplugin.Resolver, defaultSpace string) (RenderResult, error) {
	return renderConfluencePageWithLogger(ctx, page, flavorName, resolver, defaultSpace, zerolog.Nop())
}

func renderConfluencePageWithLogger(ctx context.Context, page *goconfluence.Content, flavorName string, resolver *confluenceplugin.Resolver, defaultSpace string, logger zerolog.Logger) (RenderResult, error) {
	if err := ctx.Err(); err != nil {
		return RenderResult{}, err
	}
	plugin := confluenceplugin.New(flavorName,
		confluenceplugin.WithLogger(logger),
		confluenceplugin.WithRemoteMacros(resolver, page, defaultSpace))
	conv := newConfluenceConverter(plugin, logger)
	doc, err := confluenceplugin.ParseStorage(page.Body.Storage.Value)
	if err != nil {
		return RenderResult{}, fmt.Errorf("parsing HTML: %w", err)
	}
	// Scan before converting so the references come from the untouched tree.
	gliffy := map[string][]confluenceplugin.GliffyReference{
		page.ID: confluenceplugin.GliffyReferences(doc, page.ID),
	}
	markdown, err := conv.ConvertNode(doc, converter.WithContext(ctx))
	if err != nil {
		return RenderResult{}, fmt.Errorf("converting HTML to Markdown: %w", err)
	}
	if err := plugin.Err(); err != nil {
		return RenderResult{}, fmt.Errorf("rendering Confluence macro: %w", err)
	}
	referenced := plugin.ReferencedPages()
	for _, included := range referenced {
		gliffy[included.ID] = resolver.GliffyReferences(included)
	}
	return RenderResult{Markdown: markdown, ReferencedPages: referenced, GliffyReferences: gliffy}, nil
}
