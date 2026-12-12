package exporter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"

	"github.com/rs/zerolog"

	"github.com/c4rth/conf2md/internal/confluenceplugin"
	"github.com/c4rth/conf2md/internal/gliffy"
	"github.com/c4rth/conf2md/internal/goconfluence"
	"github.com/c4rth/conf2md/internal/storage"
)

// PartialSuccessError reports errors that did not prevent the export from
// completing the remaining work.
type PartialSuccessError struct {
	errs []error
}

// Failures returns the individual errors collected during the export.
func (e *PartialSuccessError) Failures() []error {
	return e.errs
}

// Error summarises the failures.
func (e *PartialSuccessError) Error() string {
	return fmt.Sprintf("partial success: %d error(s): %v", len(e.errs), errors.Join(e.errs...))
}

// Unwrap returns the individual failures.
func (e *PartialSuccessError) Unwrap() []error {
	return e.errs
}

func partialSuccess(errorsList []error) error {
	if len(errorsList) == 0 {
		return nil
	}
	return NewPartialSuccessError(errorsList...)
}

// failureCollector gathers the recoverable errors of one export step.
type failureCollector struct {
	errs []error
}

// add records any error as a failure. It returns the context error instead
// when the export was cancelled, because the remaining work must stop.
func (f *failureCollector) add(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	f.errs = append(f.errs, err)
	return nil
}

// tolerate records only partial-success errors, flattening them. Cancellation
// and any other error are returned unchanged so the caller can wrap and stop.
func (f *failureCollector) tolerate(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	partial, ok := errors.AsType[*PartialSuccessError](err)
	if !ok {
		return err
	}
	f.errs = append(f.errs, partial.errs...)
	return nil
}

// err returns a PartialSuccessError when failures were recorded, otherwise nil.
func (f *failureCollector) err() error {
	return partialSuccess(f.errs)
}

// NewPartialSuccessError wraps the failures of an export that otherwise completed.
func NewPartialSuccessError(failures ...error) *PartialSuccessError {
	return &PartialSuccessError{errs: failures}
}

const gliffyMediaType = "application/gliffy+json"

type attachmentExporter struct {
	options ExportOptions
	source  PageSource
	output  OutputWriter
	logger  zerolog.Logger
}

func newAttachmentExporter(options ExportOptions, source PageSource, output OutputWriter, logger zerolog.Logger) *attachmentExporter {
	return &attachmentExporter{
		options: options,
		source:  source,
		output:  output,
		logger:  logger,
	}
}

// attachmentJob is one attachment to download.
type attachmentJob struct {
	attachment goconfluence.Results
	pageID     string
}

// downloadAttachments downloads the attachments of content plus the Gliffy diagrams it embeds from other pages.
func (e *attachmentExporter) downloadAttachments(ctx context.Context, outputDir string, content *goconfluence.Content, gliffy []confluenceplugin.GliffyReference) error {
	e.logger.Info().Str("page_id", content.ID).Str("title", content.Title).Msg("checking page attachments")
	var failures failureCollector
	var jobs []attachmentJob
	jobs, err := e.pageAttachmentJobs(ctx, content, jobs, &failures)
	if err != nil {
		return err
	}
	jobs, err = e.gliffyReferenceJobs(ctx, gliffy, jobs, &failures)
	if err != nil {
		return err
	}
	if err := e.runDownloads(ctx, outputDir, uniqueJobs(jobs), &failures); err != nil {
		return err
	}
	return failures.err()
}

// pageAttachmentJobs lists every attachment of the page itself.
func (e *attachmentExporter) pageAttachmentJobs(ctx context.Context, content *goconfluence.Content, jobs []attachmentJob, failures *failureCollector) ([]attachmentJob, error) {
	var expanded *goconfluence.Search
	if content.Children != nil {
		expanded = content.Children.Attachment
	}
	attachments, err := e.source.GetAttachments(ctx, content.ID, expanded)
	if err != nil {
		return jobs, failures.add(ctx, fmt.Errorf("fetch attachments for page: %w", err))
	}
	for _, attachment := range attachments.Results {
		jobs = append(jobs, attachmentJob{attachment: attachment, pageID: content.ID})
	}
	return jobs, nil
}

// gliffyReferenceJobs lists the Gliffy diagrams that the page embeds from other pages.
func (e *attachmentExporter) gliffyReferenceJobs(ctx context.Context, references []confluenceplugin.GliffyReference, jobs []attachmentJob, failures *failureCollector) ([]attachmentJob, error) {
	attachmentsByPage := make(map[string]*goconfluence.Search)
	for _, reference := range references {
		pageAttachments, found := attachmentsByPage[reference.PageID]
		if !found {
			var err error
			pageAttachments, err = e.source.GetAttachments(ctx, reference.PageID, nil)
			if err != nil {
				err = failures.add(ctx, fmt.Errorf("fetch attachments for referenced page %s: %w", reference.PageID, err))
				if err != nil {
					return jobs, err
				}
				continue
			}
			attachmentsByPage[reference.PageID] = pageAttachments
		}

		foundAttachment := false
		for _, attachment := range pageAttachments.Results {
			if attachment.Title == reference.Name || attachment.Title == reference.Name+".png" {
				jobs = append(jobs, attachmentJob{attachment: attachment, pageID: reference.PageID})
				foundAttachment = true
			}
		}
		if !foundAttachment {
			missing := fmt.Errorf("referenced Gliffy attachment %q not found on page %s", reference.Name, reference.PageID)
			if err := failures.add(ctx, missing); err != nil {
				return jobs, err
			}
		}
	}
	return jobs, nil
}

// uniqueJobs drops repeated attachments, so no file is downloaded or written twice.
func uniqueJobs(jobs []attachmentJob) []attachmentJob {
	seen := make(map[string]struct{}, len(jobs))
	unique := jobs[:0]
	for _, job := range jobs {
		if job.attachment.ID != "" {
			if _, ok := seen[job.attachment.ID]; ok {
				continue
			}
			seen[job.attachment.ID] = struct{}{}
		}
		unique = append(unique, job)
	}
	return unique
}

// runDownloads downloads the jobs with a bounded number of workers. Failures are recorded in job order.
func (e *attachmentExporter) runDownloads(ctx context.Context, outputDir string, jobs []attachmentJob, failures *failureCollector) error {
	results := make([]error, len(jobs))
	workers := min(e.options.workers(), len(jobs))
	if workers <= 1 {
		for i, job := range jobs {
			results[i] = e.downloadAttachment(ctx, outputDir, job.attachment, job.pageID)
			if ctx.Err() != nil {
				break
			}
		}
	} else {
		queue := make(chan int)
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				for i := range queue {
					results[i] = e.downloadAttachment(ctx, outputDir, jobs[i].attachment, jobs[i].pageID)
				}
			})
		}
	feed:
		for i := range jobs {
			select {
			case queue <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(queue)
		wg.Wait()
	}
	for _, err := range results {
		if err := failures.add(ctx, err); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (e *attachmentExporter) downloadAttachment(ctx context.Context, outputDir string, attachment goconfluence.Results, pageID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	filePath := filepath.Join(e.options.OutputDir, outputDir, "attachments", storage.SanitizeFilename(attachment.Title))
	mediaType := ""
	if attachment.Metadata != nil {
		mediaType = attachment.Metadata.MediaType
	}
	e.logger.Info().Str("attachment_id", attachment.ID).Str("page_id", pageID).
		Str("title", attachment.Title).Str("media_type", mediaType).Msg("downloading attachment")
	if attachment.Links == nil || attachment.Links.Download == "" {
		return fmt.Errorf("attachment %q on page %s has no download link", attachment.Title, pageID)
	}

	streamer, canStream := e.source.(attachmentStreamer)
	if canStream && mediaType != gliffyMediaType {
		err := e.output.WriteFileStream(filePath, func(w io.Writer) error {
			return streamer.GetAttachmentTo(ctx, attachment.Links.Download, w)
		})
		if err != nil {
			return fmt.Errorf("download attachment %q from page %s to %s: %w", attachment.Title, pageID, filePath, err)
		}
		return nil
	}

	attachmentContent, err := e.source.GetAttachment(ctx, attachment.Links.Download)
	if err != nil {
		return fmt.Errorf("fetch attachment %q from page %s: %w", attachment.Title, pageID, err)
	}
	if err := e.output.WriteFile(filePath, attachmentContent); err != nil {
		return fmt.Errorf("write attachment %q to %s: %w", attachment.Title, filePath, err)
	}
	if mediaType == gliffyMediaType {
		return e.convertGliffyAttachment(outputDir, attachment, attachmentContent)
	}
	return nil
}

func (e *attachmentExporter) convertGliffyAttachment(outputDir string, attachment goconfluence.Results, content []byte) error {
	e.logger.Info().Str("title", attachment.Title).Msg("found Gliffy diagram")
	drawio, err := gliffy.Convert(content)
	if err != nil {
		return fmt.Errorf("convert Gliffy attachment %q: %w", attachment.Title, err)
	}
	for _, warning := range drawio.Warnings {
		e.logger.Warn().Str("attachment", attachment.Title).Str("warning", warning).Msg("gliffy conversion warning")
	}
	filePath := filepath.Join(e.options.OutputDir, outputDir, "attachments", storage.SanitizeFilename(attachment.Title)+".drawio")
	if err := e.output.WriteFile(filePath, drawio.XML); err != nil {
		return fmt.Errorf("write Draw.io attachment %q to %s: %w", attachment.Title, filePath, err)
	}
	return nil
}
