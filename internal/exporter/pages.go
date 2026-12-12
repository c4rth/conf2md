package exporter

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/mkdocs"
	"github.com/c4rth/conf2md/internal/storage"
)

type pageExporter struct {
	options  ExportOptions
	renderer MarkdownRenderer
	output   OutputWriter
	logger   zerolog.Logger
}

func newPageExporter(options ExportOptions, renderer MarkdownRenderer, output OutputWriter, logger zerolog.Logger) *pageExporter {
	return &pageExporter{
		options:  options,
		renderer: renderer,
		output:   output,
		logger:   logger,
	}
}

func pageOutputLocation(content *goconfluence.Content, children *goconfluence.Search, level int, outputDir, pageName string) (string, string) {
	if pageName == "" {
		pageName = storage.SanitizeFilename(content.Title)
	}
	if level != 0 && children != nil && len(children.Results) == 0 {
		return outputDir, pageName
	}
	if level != 0 {
		outputDir = filepath.Join(outputDir, pageName)
	}
	return outputDir, "index"
}

func uniqueChildPageNames(children []goconfluence.Results) []string {
	names := make([]string, len(children))
	counts := make(map[string]int, len(children))
	for _, child := range children {
		counts[storage.SanitizeFilename(child.Title)]++
	}

	used := make(map[string]struct{}, len(children))
	for i, child := range children {
		sanitizeFilename := storage.SanitizeFilename(child.Title)
		name := sanitizeFilename
		if counts[sanitizeFilename] > 1 {
			suffix := storage.SanitizeFilename(child.ID)
			if suffix == "untitled" {
				suffix = strconv.Itoa(i + 1)
			}
			name += "-" + suffix
		}

		candidate := name
		for suffix := 2; ; suffix++ {
			if _, exists := used[candidate]; !exists {
				break
			}
			candidate = name + "-" + strconv.Itoa(suffix)
		}
		names[i] = candidate
		used[candidate] = struct{}{}
	}
	return names
}

func (p *pageExporter) convertAndWritePage(ctx context.Context, content *goconfluence.Content, outputDir, filename string, mkDoc *mkdocs.Node) (*mkdocs.Node, RenderResult, error) {
	result, err := p.renderer.Render(ctx, content, p.options.Markdown)
	if err != nil {
		return nil, RenderResult{}, fmt.Errorf("convert Confluence page %q to Markdown: %w", content.Title, err)
	}

	outFile := filepath.Join(p.options.OutputDir, outputDir, filename+".md")
	p.logger.Debug().Str("file", outFile).Str("title", content.Title).Msg("adding page to MkDocs")
	relativePath, err := filepath.Rel(p.options.OutputDir, outFile)
	if err != nil {
		return nil, RenderResult{}, fmt.Errorf("resolve MkDocs page path: %w", err)
	}
	childMkDoc := mkdocs.New(
		content.Title,
		filepath.ToSlash(relativePath),
	)
	mkDoc.AddChild(childMkDoc)
	if err := p.output.WriteFile(outFile, result.Markdown); err != nil {
		return nil, RenderResult{}, fmt.Errorf("write Markdown file: %w", err)
	}
	p.logger.Info().Str("file", outFile).Msg("wrote markdown file")
	return childMkDoc, result, nil
}
