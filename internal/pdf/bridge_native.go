//go:build pdf_oxide_native && cgo

package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"math"
	"runtime"
	"sync"

	pdfoxide "github.com/yfedoseev/pdf_oxide/go"
)

var (
	nativeInitOnce sync.Once
	nativeInitErr  error
)

// Initialize verifies that the linked native library matches the pinned Go
// binding and disables pdf_oxide's process-global native logs.
func Initialize() error {
	nativeInitOnce.Do(func() {
		version := linkedNativeVersion()
		if version != expectedNativeVersion {
			nativeInitErr = fmt.Errorf("linked pdf_oxide version is %q, want %q", version, expectedNativeVersion)
			return
		}
		silenceNativeLogs()
		if err := InitializeHunspell(); err != nil {
			nativeInitErr = fmt.Errorf("initialize Russian Hunspell dictionary: %w", err)
		}
	})
	return nativeInitErr
}

func OpenDocument(content []byte) (*Document, error) {
	if err := Initialize(); err != nil {
		return nil, err
	}
	native, err := pdfoxide.OpenFromBytes(content)
	runtime.KeepAlive(content)
	if err != nil {
		return nil, err
	}
	if native == nil {
		return nil, errors.New("pdf_oxide returned an empty document")
	}
	return &Document{reader: nativeDocument{document: native, content: content, recovery: &nativeTextRecovery{}}, content: content}, nil
}

type nativeDocument struct {
	document *pdfoxide.PdfDocument
	content  []byte
	recovery *nativeTextRecovery
}

func (document nativeDocument) Close() error {
	return document.document.Close()
}

func (document nativeDocument) PageCount() (int, error) {
	return document.document.PageCount()
}

func (document nativeDocument) ExtractPage(index int) (PageLayout, error) {
	annotations, annotationErr := document.document.Annotations(index)
	lines, err := document.document.ExtractTextLines(index)
	if err != nil {
		return PageLayout{}, fmt.Errorf("extract PDF text lines: %w", err)
	}
	words, err := document.document.ExtractWords(index)
	if err != nil {
		return PageLayout{}, fmt.Errorf("extract PDF words: %w", err)
	}
	chars, err := document.document.ExtractChars(index)
	if err != nil {
		return PageLayout{}, fmt.Errorf("extract PDF characters: %w", err)
	}

	styles := map[string]FontStyle{}
	structured, structuredErr := document.document.ExtractStructured(index)
	if structuredErr == nil {
		styles, structuredErr = parseStructuredFontStyles(structured)
	}
	if structuredErr != nil {
		slog.Warn("PDF structured font style extraction failed", "event", "pdf_font_style_extract_failed", "page", index+1, "error", structuredErr.Error())
		styles = map[string]FontStyle{}
	}

	lineRecords := make([]nativeLineRecord, 0, len(lines))
	for _, line := range lines {
		lineRecords = append(lineRecords, nativeLineRecord{
			Text:  line.Text,
			BBox:  NewRect(line.X, line.Y, line.Width, line.Height),
			Words: line.WordCount,
		})
	}
	wordRecords := make([]nativeWordRecord, 0, len(words))
	for _, word := range words {
		wordRecords = append(wordRecords, nativeWordRecord{
			Text:            word.Text,
			BBox:            NewRect(word.X, word.Y, word.Width, word.Height),
			FontName:        word.FontName,
			FontSize:        word.FontSize,
			Bold:            word.IsBold,
			Sequence:        uint64(word.Sequence),
			RotationDegrees: word.RotationDegrees,
		})
	}
	charRecords := make([]nativeCharRecord, 0, len(chars))
	hasReplacementCharacter := false
	for _, character := range chars {
		if character.Char == '\uFFFD' {
			hasReplacementCharacter = true
		}
		charRecords = append(charRecords, nativeCharRecord{
			Char:            character.Char,
			BBox:            NewRect(character.X, character.Y, character.Width, character.Height),
			FontName:        character.FontName,
			FontSize:        character.FontSize,
			Synthetic:       character.Synthetic,
			Sequence:        character.Sequence,
			RotationDegrees: charRotation(character),
			Ascent:          character.Ascent,
			Descent:         character.Descent,
			RenderedAdvance: character.RenderedAdvance,
			Color:           character.Color,
			StrokeColor:     character.StrokeColor,
			RenderMode:      character.RenderMode,
		})
	}

	page := buildPageLayout(index, lineRecords, wordRecords, charRecords, styles)
	links := make([]LinkAnnotation, 0, len(annotations))
	if annotationErr == nil {
		for _, annotation := range annotations {
			links = append(links, LinkAnnotation{
				URI:  annotation.LinkURI,
				Rect: NewRect(annotation.X, annotation.Y, annotation.Width, annotation.Height),
			})
		}
	}
	repairPageText(page.Lines, links)
	if hasReplacementCharacter || page.Consistency.MissingCharacters > 0 || needsSourceSpacingRecovery(page.Lines) {
		recovered := document.recovery.repairPage(page.Lines, document.content, index)
		if recovered > 0 {
			slog.Info("PDF source recovery applied", "event", "pdf_source_recovery_applied", "page", index+1, "repairs", recovered)
		}
		markdown, markdownErr := document.document.ToMarkdown(index)
		if markdownErr != nil {
			slog.Warn("PDF Markdown link repair failed", "event", "pdf_markdown_link_repair_failed", "page", index+1, "error", markdownErr.Error())
		} else {
			repairWrappedURLsFromMarkdownTargets(page.Lines, markdown)
		}
	}
	slog.Info("PDF line text consistency", "event", "pdf_line_text_consistency", "page", index+1,
		"lines", page.Consistency.LineCount,
		"expected_words", page.Consistency.ExpectedWords,
		"output_words", page.Consistency.OutputWords,
		"word_count_mismatches", page.Consistency.WordCountMismatches,
		"source_characters", page.Consistency.SourceCharacters,
		"output_characters", page.Consistency.OutputCharacters,
		"fallback_lines", page.Consistency.FallbackLineCount,
		"fallback_words", page.Consistency.FallbackWordCount,
		"missing_characters", page.Consistency.MissingCharacters)
	return page, nil
}

func (document nativeDocument) ExtractPageImages(index int, lines []StyledLine, budget *ImageBudget) ([]PositionedImage, error) {
	page, pageErr := document.document.PageInfo(index)
	var media Rect
	if pageErr == nil {
		media = NewRect(page.MediaBox.X, page.MediaBox.Y, page.MediaBox.Width, page.MediaBox.Height)
	}
	paths, pathsErr := document.document.ExtractPaths(index)
	renderedPaths := make([]RenderedPathRecord, 0, len(paths))
	if pathsErr == nil {
		for _, path := range paths {
			renderedPaths = append(renderedPaths, RenderedPathRecord{BBox: NewRect(path.RenderedX, path.RenderedY, path.RenderedW, path.RenderedH)})
		}
	}
	if pathsErr == nil && pageErr == nil {
		candidates := orangeQuoteRuleCandidates(renderedPaths)
		if len(candidates) > 0 && renderBudgetAllowsPageAtDPI(media, 72) {
			if rendered, renderErr := document.renderPagePNG(index, 72); renderErr == nil {
				rules := make([]Rect, 0, len(candidates))
				for _, candidate := range candidates {
					if renderedHasOrangeQuoteRule(rendered, media, candidate) {
						rules = append(rules, candidate)
					}
				}
				markLinesWithQuoteRules(lines, rules)
			}
		}
	}

	images, err := document.document.Images(index)
	if err != nil {
		slog.Warn("PDF page image extraction failed; continuing with text", "event", "pdf_image_extract_failed", "page", index+1, "error", err.Error())
	} else {
		records := make([]PDFImageRecord, 0, len(images))
		for _, source := range images {
			record := PDFImageRecord{
				Width: source.Width, Height: source.Height, Format: source.Format,
				Colorspace: source.Colorspace, BitsPerComponent: source.BitsPerComponent,
				Data: source.Data,
			}
			if source.BBox != nil {
				placement := NewRect(source.BBox.X, source.BBox.Y, source.BBox.Width, source.BBox.Height)
				record.Placement = &placement
			}
			records = append(records, record)
		}
		positioned := processPDFImageRecords(records, budget)
		if len(positioned) > 0 {
			return positioned, nil
		}
	}

	if pageErr != nil || pathsErr != nil {
		if pageHasOnlyPrintedPageLabel(lines, index) {
			return document.renderStandalonePageImage(index, media, lines, budget), nil
		}
		return nil, nil
	}
	figures := extractVectorFigures(renderedPaths, media, lines)
	if len(figures) == 0 || !RenderBudgetAllowsPage(media) {
		if pageHasOnlyPrintedPageLabel(lines, index) {
			return document.renderStandalonePageImage(index, media, lines, budget), nil
		}
		return nil, nil
	}
	pageImage, err := document.renderPagePNG(index, 150)
	if err != nil || pageImage.Bounds().Dx() == 0 || pageImage.Bounds().Dy() == 0 {
		return nil, nil
	}

	positioned := make([]PositionedImage, 0, len(figures))
	for _, figure := range figures {
		if !ReserveImageSlot(budget) {
			break
		}
		crop, ok := cropRenderedPage(pageImage, media, figure.Crop)
		if !ok || !ImageWithinBudget(crop.Bounds().Dx(), crop.Bounds().Dy(), budget) {
			continue
		}
		uri, width, height, err := OptimizeDecodedImage(crop)
		if err != nil {
			continue
		}
		markup, safe := inlineJPEGImageHTML(uri, width, height)
		if !safe || !InlineImageWithinBudget(markup, budget) {
			continue
		}
		center := figure.BBox.Y + figure.BBox.Height/2
		positioned = append(positioned, PositionedImage{Y: &center, HTML: markup})
	}
	if len(positioned) == 0 && pageHasOnlyPrintedPageLabel(lines, index) {
		return document.renderStandalonePageImage(index, media, lines, budget), nil
	}
	return positioned, nil
}

func (document nativeDocument) renderStandalonePageImage(index int, media Rect, lines []StyledLine, budget *ImageBudget) []PositionedImage {
	if !RenderBudgetAllowsPage(media) {
		return nil
	}
	rendered, err := document.renderPagePNG(index, 150)
	if err != nil || !renderedPageHasContentOutsidePrintedPageLabel(rendered, media, lines, index) {
		return nil
	}
	if !ReserveImageSlot(budget) || !ImageWithinBudget(rendered.Bounds().Dx(), rendered.Bounds().Dy(), budget) {
		return nil
	}
	uri, width, height, err := OptimizeDecodedImage(rendered)
	if err != nil {
		return nil
	}
	markup, safe := inlineJPEGImageHTML(uri, width, height)
	if !safe || !InlineImageWithinBudget(markup, budget) {
		return nil
	}
	return []PositionedImage{{HTML: markup}}
}

func (document nativeDocument) renderPagePNG(index int, dpi int) (image.Image, error) {
	rendered, err := document.document.RenderPageWithOptions(index, pdfoxide.RenderOptions{
		Dpi: dpi, Format: pdfoxide.RenderFormatPng,
	}.WithAnnotationsOff())
	if err != nil {
		return nil, err
	}
	defer rendered.Close()
	data, err := rendered.Bytes()
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}

func charRotation(character pdfoxide.Char) float32 {
	if !character.HasMatrix {
		return 0
	}
	degrees := float32(math.Atan2(float64(character.Matrix[1]), float64(character.Matrix[0])) * 180 / math.Pi)
	for _, quadrant := range []float32{0, 90, 180, -90} {
		if math.Abs(float64(degrees-quadrant)) <= 1 {
			return quadrant
		}
	}
	return degrees
}
