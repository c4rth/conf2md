package converter

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/JohannesKaufmann/dom"
	"github.com/rs/zerolog"
	"golang.org/x/net/html"

	"conf2md/internal/gliffy"
	"conf2md/internal/goconfluence"
	"conf2md/internal/storage"
)

type gliffyAttachmentReference struct {
	pageID string
	name   string
}

// PartialSuccessError reports errors that did not prevent the export from
// completing the remaining work.
type PartialSuccessError struct {
	errors []error
}

func (e *PartialSuccessError) Error() string {
	return fmt.Sprintf("partial success: %v", errors.Join(e.errors...))
}

func (e *PartialSuccessError) Unwrap() []error {
	return e.errors
}

func partialSuccess(errorsList []error) error {
	if len(errorsList) == 0 {
		return nil
	}
	return &PartialSuccessError{errors: errorsList}
}

type attachmentExporter struct {
	ctx     context.Context
	options ExportOptions
	source  PageSource
	output  OutputWriter
	logger  zerolog.Logger
}

func newAttachmentExporter(ctx context.Context, options ExportOptions, source PageSource, output OutputWriter, logger zerolog.Logger) *attachmentExporter {
	return &attachmentExporter{
		ctx:     ctx,
		options: options,
		source:  source,
		output:  output,
		logger:  logger,
	}
}

func (c *Crawler) downloadAttachments(outputDir string, content *goconfluence.Content) error {
	return c.attachments.downloadAttachments(outputDir, content)
}

func (e *attachmentExporter) downloadAttachments(outputDir string, content *goconfluence.Content) error {
	e.logger.Info().Str("page_id", content.ID).Msgf("checking attachments for page: %s", content.Title)
	var failures []error
	attachments, err := e.source.GetAttachments(e.ctx, content.ID)
	if err != nil {
		if ctxErr := e.ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		failures = append(failures, fmt.Errorf("fetching attachments for page: %w", err))
		attachments = &goconfluence.Search{}
	}
	for _, attachment := range attachments.Results {
		if err := e.downloadAttachment(e.ctx, outputDir, attachment, content.ID); err != nil {
			if ctxErr := e.ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			failures = append(failures, err)
		}
		if err := e.ctx.Err(); err != nil {
			return err
		}
	}

	references, err := gliffyAttachmentReferences(content.Body.Storage.Value, content.ID)
	if err != nil {
		return fmt.Errorf("finding Gliffy attachment references: %w", err)
	}
	attachmentsByPage := make(map[string]*goconfluence.Search)
	for _, reference := range references {
		pageAttachments, found := attachmentsByPage[reference.pageID]
		if !found {
			pageAttachments, err = e.source.GetAttachments(e.ctx, reference.pageID)
			if err != nil {
				if ctxErr := e.ctx.Err(); ctxErr != nil {
					return ctxErr
				}
				failures = append(failures, fmt.Errorf("fetching attachments for referenced page %s: %w", reference.pageID, err))
				continue
			}
			attachmentsByPage[reference.pageID] = pageAttachments
		}

		foundAttachment := false
		for _, attachment := range pageAttachments.Results {
			if attachment.Title == reference.name || attachment.Title == reference.name+".png" {
				if err := e.downloadAttachment(e.ctx, outputDir, attachment, reference.pageID); err != nil {
					if ctxErr := e.ctx.Err(); ctxErr != nil {
						return ctxErr
					}
					failures = append(failures, err)
				}
				foundAttachment = true
			}
		}
		if !foundAttachment {
			failures = append(failures, fmt.Errorf("referenced Gliffy attachment %q not found on page %s", reference.name, reference.pageID))
		}
	}
	return partialSuccess(failures)
}

func gliffyAttachmentReferences(storageValue, currentPageID string) ([]gliffyAttachmentReference, error) {
	doc, err := html.Parse(strings.NewReader(storageValue))
	if err != nil {
		return nil, err
	}

	var references []gliffyAttachmentReference
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "ac:structured-macro" &&
			dom.GetAttributeOr(node, "ac:name", "") == "gliffy" {
			pageID := strings.TrimSpace(getMacroParameterText(node, "pageid"))
			name := strings.TrimSpace(getMacroParameterText(node, "name"))
			if pageID != "" && pageID != currentPageID && name != "" {
				references = append(references, gliffyAttachmentReference{pageID: pageID, name: name})
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return references, nil
}

func getMacroParameterText(node *html.Node, parameterName string) string {
	parameter := dom.FindFirstNode(node, func(candidate *html.Node) bool {
		return dom.NodeName(candidate) == "ac:parameter" &&
			dom.GetAttributeOr(candidate, "ac:name", "") == parameterName
	})
	if parameter == nil {
		return ""
	}
	return dom.CollectText(parameter)
}

func (c *Crawler) downloadAttachment(ctx context.Context, outputDir string, attachment goconfluence.Results, pageID string) {
	_ = c.attachments.downloadAttachment(ctx, outputDir, attachment, pageID)
}

func (e *attachmentExporter) downloadAttachment(ctx context.Context, outputDir string, attachment goconfluence.Results, pageID string) error {
	mediaType := ""
	if attachment.Metadata != nil {
		mediaType = attachment.Metadata.MediaType
	}
	e.logger.Info().Str("attachment_id", attachment.ID).Msgf("downloading attachment: '%s' type: %s for page: %s", attachment.Title, mediaType, pageID)
	if attachment.Links == nil || attachment.Links.Download == "" {
		return fmt.Errorf("attachment %q on page %s has no download link", attachment.Title, pageID)
	}

	attachmentContent, err := e.source.GetAttachment(ctx, attachment.Links.Download)
	if err != nil {
		e.logger.Error().Err(err).Msgf("error fetching attachment by URL: %s", attachment.Links.Download)
		return fmt.Errorf("fetching attachment %q from page %s: %w", attachment.Title, pageID, err)
	}
	filePath := filepath.Join(e.options.OutputDir, outputDir, "attachments", storage.SanitizeFilename(attachment.Title))
	if err := e.output.WriteFile(filePath, attachmentContent); err != nil {
		e.logger.Error().Err(err).Msgf("error writing attachment to file: %s", filePath)
		return fmt.Errorf("writing attachment %q to %s: %w", attachment.Title, filePath, err)
	}
	if mediaType == "application/gliffy+json" {
		return e.convertGliffyAttachment(outputDir, attachment, attachmentContent)
	}
	return nil
}

func (c *Crawler) convertGliffyAttachment(outputDir string, attachment goconfluence.Results, content []byte) {
	_ = c.attachments.convertGliffyAttachment(outputDir, attachment, content)
}

func (e *attachmentExporter) convertGliffyAttachment(outputDir string, attachment goconfluence.Results, content []byte) error {
	e.logger.Info().Msgf("found Gliffy diagram: '%s'", attachment.Title)
	drawio, err := gliffy.Convert(content)
	if err != nil {
		e.logger.Error().Err(err).Msgf("error converting Gliffy diagram: %s", attachment.Title)
		return fmt.Errorf("converting Gliffy attachment %q: %w", attachment.Title, err)
	}
	filePath := filepath.Join(e.options.OutputDir, outputDir, "attachments", storage.SanitizeFilename(attachment.Title)+".drawio")
	if err := e.output.WriteFile(filePath, drawio.XML); err != nil {
		e.logger.Error().Err(err).Msgf("error writing Draw.io file: %s", filePath)
		return fmt.Errorf("writing Draw.io attachment %q to %s: %w", attachment.Title, filePath, err)
	}
	return nil
}
