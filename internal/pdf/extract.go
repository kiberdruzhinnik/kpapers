package pdf

import (
	"errors"
	"strings"
	"unicode"
)

const extractionPipelineRevision = 60

type PDFOutput uint8

const (
	OutputCLI PDFOutput = iota
	OutputPublication
)

func CacheFingerprint(sourceFingerprint string) string {
	return "pdf-text-v60:pdf_oxide:" + sourceFingerprint
}

// ExtractPDF produces the common page, text, HTML, and Markdown result.
func ExtractPDF(content []byte, maximumBytes uint64) (ExtractedText, error) {
	if uint64(len(content)) > maximumBytes {
		return ExtractedText{}, errors.New("PDF exceeds configured size limit")
	}
	if !strings.HasPrefix(string(content), "%PDF-") {
		return ExtractedText{}, errors.New("source is not a PDF file")
	}
	document, err := OpenDocument(content)
	if err != nil {
		return ExtractedText{}, errors.New("PDF document load failed: " + err.Error())
	}
	defer document.Close()
	pageCount, err := document.PageCount()
	if err != nil {
		return ExtractedText{}, errors.New("PDF page count failed: " + err.Error())
	}
	if pageCount == 0 {
		return ExtractedText{}, errors.New("PDF contains no pages")
	}
	pages := make([][]StyledLine, 0, pageCount)
	pageImages := make([][]PositionedImage, 0, pageCount)
	budget := &ImageBudget{}
	for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
		layout, err := document.ExtractPage(pageIndex)
		if err != nil {
			return ExtractedText{}, errors.New("PDF text extraction failed on page " + stringInt(pageIndex+1) + ": " + err.Error())
		}
		lines := textLinesToStyledLines(layout.Lines)
		images, err := document.ExtractPageImages(pageIndex, lines, budget)
		if err != nil {
			images = nil
		}
		pages = append(pages, lines)
		pageImages = append(pageImages, images)
	}
	return finalizePagesWithImages(pages, pageImages, pageCount)
}

// ProcessPDF applies filename-specific publication policy after common PDF
// extraction and reports the document's promotion classification.
func ProcessPDF(filename string, content []byte, maximumBytes uint64, output PDFOutput) (ExtractedText, string, error) {
	extracted, err := ExtractPDF(content, maximumBytes)
	if err != nil {
		return ExtractedText{}, "", err
	}
	repairSponsrTitleFromFilename(filename, &extracted)
	removeSNMIPublicationTimestamp(filename, &extracted)
	if output == OutputPublication {
		extracted.HTML = NormalizeArticleHeadingHTML(extracted.HTML, filename)
		extracted.Markdown = HTMLToMarkdown(extracted.HTML)
	}
	return extracted, classifyPromotion(filename, extracted.FirstPage), nil
}

func finalizePagesWithImages(pages [][]StyledLine, pageImages [][]PositionedImage, pageCount int) (ExtractedText, error) {
	if len(pageImages) < len(pages) {
		pageImages = append(pageImages, make([][]PositionedImage, len(pages)-len(pageImages))...)
	}
	if len(pageImages) > len(pages) {
		pageImages = pageImages[:len(pages)]
	}
	removeSkladchikAdPages(&pages, &pageImages)
	stripTrailingSponsrNavigation(&pages, &pageImages)
	if len(pageImages) < len(pages) {
		pageImages = append(pageImages, make([][]PositionedImage, len(pages)-len(pageImages))...)
	}
	if len(pageImages) > len(pages) {
		pageImages = pageImages[:len(pages)]
	}
	stripPageLabelsByContentPosition(pages)
	if len(pages) > 0 {
		stripSponsrPreamble(&pages[0])
		stripCrimsonAnalyticsPreamble(&pages[0])
	}
	stripSponsrBranding(pages)
	stripImagesAboveFirstContentLine(pages, pageImages)
	expandQuoteSpans(pages, pageImages)
	firstPage := ""
	if len(pages) > 0 {
		lines := make([]string, len(pages[0]))
		for index := range pages[0] {
			lines[index] = pages[0][index].Text()
		}
		firstPage = normalizeText(strings.Join(lines, "\n"))
	}
	pageText := normalizeText(pagesToText(pages))
	if !containsAlphanumeric(pageText) {
		return ExtractedText{}, errors.New("PDF contains no usable native text")
	}
	html := LinesAndImagesToHTML(pages, pageImages)
	markdown := HTMLToMarkdown(html)
	return ExtractedText{FullText: pageText, HTML: html, Markdown: markdown, FirstPage: firstPage, PageCount: pageCount}, nil
}

func containsAlphanumeric(text string) bool {
	for _, character := range text {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return true
		}
	}
	return false
}
