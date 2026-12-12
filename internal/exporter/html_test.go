package exporter

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/flavor"
	"github.com/c4rth/conf2md/internal/goconfluence"
)

func convertConfluenceToMarkdown(content string) ([]byte, error) {
	return convertTestContentFlavor(content, flavor.MarkdownPymdownx)
}

func convertTestContentFlavor(content, flavorName string) ([]byte, error) {
	return convertContent(context.Background(), content, flavorName, zerolog.Nop())
}

func renderTestConfluencePage(ctx context.Context, page *goconfluence.Content, flavorName string, resolver *confluenceplugin.Resolver, defaultSpace string) (RenderResult, error) {
	return renderConfluencePage(ctx, page, renderOptions{
		flavorName:   flavorName,
		resolver:     resolver,
		defaultSpace: defaultSpace,
		logger:       zerolog.Nop(),
	})
}
