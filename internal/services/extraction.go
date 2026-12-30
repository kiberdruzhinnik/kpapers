package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/logging"
	"github.com/kiberdruzhinnik/kpapers/internal/providers"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/cached_content"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
)

type PDFOutput string

const (
	OutputCLI         PDFOutput = "cli"
	OutputPublication PDFOutput = "publication"
)

type ProcessedPDF struct {
	FullText       string
	FirstPage      string
	HTML           string
	PageCount      int
	Classification string
}

// PDFProcessor is the temporary seam between refresh orchestration and the
// pdf_oxide pipeline. The concrete implementation is supplied by internal/pdf.
type PDFProcessor interface {
	CacheFingerprint(sourceFingerprint string) string
	ProcessPDF(filename string, content []byte, maximumBytes uint64, output PDFOutput) (ProcessedPDF, error)
}

type ExtractionResult struct {
	Status          string `json:"status"`
	PageCount       int    `json:"page_count"`
	Characters      int    `json:"characters"`
	FirstPageSample string `json:"first_page_sample"`
}

func ExtractDocument(ctx context.Context, database *sql.DB, documentID string, force bool, runtime config.AppConfig, processor PDFProcessor) (ExtractionResult, error) {
	target, err := documents.ActiveExtractionTarget(ctx, database, documentID)
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("%w: load extraction target", ErrInternal)
	}
	if target == nil {
		return ExtractionResult{}, ErrNotFound
	}
	if processor == nil {
		return ExtractionResult{}, fmt.Errorf("%w: PDF processor is unavailable", ErrInternal)
	}
	cacheFingerprint := processor.CacheFingerprint(target.ContentFingerprint)
	cachedFingerprint, err := cached_content.Fingerprint(ctx, database, documentID)
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("%w: load cache fingerprint", ErrInternal)
	}
	if !force && cachedFingerprint != nil && *cachedFingerprint == cacheFingerprint {
		return cachedExtractionResult(ctx, database, documentID)
	}
	effective, err := ResolveForFeed(ctx, database, target.FeedID, runtime)
	if err != nil {
		return ExtractionResult{}, ErrUpstream
	}
	provider, err := providers.ProviderForSource(target.Provider, target.SourceURL)
	if err != nil {
		return failExtraction(ctx, database, documentID, err.Error(), effective)
	}
	files, err := providers.ListRootPDFs(ctx, target.Provider, target.SourceURL, effective)
	if err != nil {
		return failExtraction(ctx, database, documentID, providerError(provider, "source listing", err.Error(), effective), effective)
	}
	var file *providers.RemotePDF
	for index := range files {
		if files[index].Path == target.SourcePath {
			file = &files[index]
			break
		}
	}
	if file == nil {
		return failExtraction(ctx, database, documentID, "source lookup failed: file is no longer present in the public folder", effective)
	}
	content, err := providers.DownloadExtractorPDF(ctx, string(provider), *file, runtime.MaxPDFBytes, effective)
	if err != nil {
		return failExtraction(ctx, database, documentID, providerError(provider, "download", err.Error(), effective), effective)
	}
	processed, err := processor.ProcessPDF(target.Filename, content, runtime.MaxPDFBytes, OutputPublication)
	if err != nil {
		return failExtraction(ctx, database, documentID, "PDF extraction failed: "+safeErrorText(err.Error()), effective)
	}
	if err := cached_content.Upsert(ctx, database, cached_content.Input{
		DocumentID:         documentID,
		ContentFingerprint: cacheFingerprint,
		ExtractedText:      processed.FullText,
		FirstPageText:      processed.FirstPage,
		SanitizedHTML:      processed.HTML,
		PageCount:          int64(processed.PageCount),
	}); err != nil {
		return failExtraction(ctx, database, documentID, "cache update failed", effective)
	}
	if err := documents.MarkSuccess(ctx, database, documentID, processed.Classification); err != nil {
		return failExtraction(ctx, database, documentID, "document status update failed", effective)
	}
	return ExtractionResult{
		Status:          "success",
		PageCount:       processed.PageCount,
		Characters:      utf8.RuneCountInString(processed.FullText),
		FirstPageSample: firstRunes(processed.FirstPage, 500),
	}, nil
}

func cachedExtractionResult(ctx context.Context, database *sql.DB, documentID string) (ExtractionResult, error) {
	if err := documents.MarkCacheRestored(ctx, database, documentID); err != nil {
		return ExtractionResult{}, fmt.Errorf("%w: restore cached document", ErrInternal)
	}
	metadata, err := cached_content.GetMetadata(ctx, database, documentID)
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("%w: load cache metadata", ErrInternal)
	}
	if metadata == nil {
		return ExtractionResult{}, fmt.Errorf("%w: find cache metadata", ErrInternal)
	}
	return ExtractionResult{
		Status:          "cached",
		PageCount:       int(metadata.PageCount),
		Characters:      int(metadata.Characters),
		FirstPageSample: firstRunes(metadata.FirstPageText, 500),
	}, nil
}

func providerError(provider providers.Provider, operation string, err string, effective proxy.EffectiveProxy) string {
	if provider == providers.FixtureProvider {
		return err
	}
	return fmt.Sprintf("%s failed: %s", operation, effective.RedactText(safeErrorText(err)))
}

func failExtraction(ctx context.Context, database *sql.DB, documentID, message string, effective proxy.EffectiveProxy) (ExtractionResult, error) {
	message = effective.RedactText(safeErrorText(message))
	logging.ServiceFailed("extract_document", message)
	if err := documents.MarkFailure(ctx, database, documentID, message); err != nil {
		return ExtractionResult{}, fmt.Errorf("%w: record extraction failure", ErrInternal)
	}
	return ExtractionResult{}, fmt.Errorf("%w: %s", ErrUpstream, message)
}

func safeErrorText(message string) string {
	words := strings.Fields(message)
	for index, word := range words {
		if strings.Contains(word, "://") {
			words[index] = "[URL redacted]"
		}
	}
	message = strings.Join(words, " ")
	runes := []rune(message)
	if len(runes) > 500 {
		return string(runes[:500])
	}
	return message
}

func firstRunes(value string, maximum int) string {
	if maximum < 0 {
		return ""
	}
	if utf8.RuneCountInString(value) <= maximum {
		return value
	}
	return string([]rune(value)[:maximum])
}
