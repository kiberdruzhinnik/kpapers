package pdf

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const extractionPipelineRevision = 63

var spacedAmpersandInitialism = regexp.MustCompile(`\b([A-Z])&\s+([A-Z])\b`)

type PDFOutput uint8

const (
	OutputCLI PDFOutput = iota
	OutputPublication
)

func CacheFingerprint(sourceFingerprint string) string {
	return "pdf-text-v" + strconv.Itoa(extractionPipelineRevision) + ":pdf_oxide:" + sourceFingerprint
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
	if err := validatePageTreeRoot(content); err != nil {
		return ExtractedText{}, err
	}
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

// validatePageTreeRoot preserves the Rust pipeline's rejection of malformed
// root /Kids arrays. The stock Go binding does not expose catalog objects, so
// inspect the uncompressed root dictionary when it is present and validate the
// indirect references that define the page tree. PDFs stored in object streams
// remain governed by pdf_oxide's own parser.
func validatePageTreeRoot(content []byte) error {
	marker := []byte("/Type /Pages")
	markerAt := bytes.Index(content, marker)
	if markerAt < 0 {
		return nil
	}
	objectStart := bytes.LastIndex(content[:markerAt], []byte("obj"))
	if objectStart < 0 {
		return nil
	}
	bodyStart := objectStart + len("obj")
	endObjectOffset := bytes.Index(content[markerAt:], []byte("endobj"))
	if endObjectOffset < 0 {
		return errors.New("PDF page tree root object is incomplete")
	}
	bodyEnd := markerAt + endObjectOffset
	body := content[bodyStart:bodyEnd]
	kidsAt := bytes.Index(body, []byte("/Kids"))
	if kidsAt < 0 {
		return errors.New("PDF page tree root has no /Kids entry")
	}
	arrayStart := bytes.IndexByte(body[kidsAt+len("/Kids"):], '[')
	if arrayStart < 0 {
		return errors.New("PDF page tree root /Kids is not an array")
	}
	arrayStart += kidsAt + len("/Kids") + 1
	arrayEndOffset := bytes.IndexByte(body[arrayStart:], ']')
	if arrayEndOffset < 0 {
		return errors.New("PDF page tree root /Kids array is incomplete")
	}
	kids := body[arrayStart : arrayStart+arrayEndOffset]
	filteredKids := make([]byte, 0, len(kids))
	for _, line := range bytes.Split(kids, []byte("\n")) {
		if commentAt := bytes.IndexByte(line, '%'); commentAt >= 0 {
			line = line[:commentAt]
		}
		filteredKids = append(filteredKids, line...)
		filteredKids = append(filteredKids, ' ')
	}
	tokens := strings.Fields(string(filteredKids))
	if len(tokens)%3 != 0 {
		return errors.New("PDF page tree root /Kids contains an invalid indirect reference")
	}
	for index := 0; index < len(tokens); index += 3 {
		if _, err := strconv.ParseUint(tokens[index], 10, 64); err != nil {
			return errors.New("PDF page tree root /Kids contains an invalid indirect reference")
		}
		if _, err := strconv.ParseUint(tokens[index+1], 10, 64); err != nil || tokens[index+2] != "R" {
			return errors.New("PDF page tree root /Kids contains an invalid indirect reference")
		}
	}
	return nil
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
	normalizeAmpersandInitialisms(&extracted)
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
		stripLeadingSkladchikPurchasePreamble(&pages[0])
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
	extracted := ExtractedText{FullText: pageText, HTML: html, Markdown: markdown, FirstPage: firstPage, PageCount: pageCount}
	normalizeAmpersandInitialisms(&extracted)
	return extracted, nil
}

func normalizeAmpersandInitialisms(extracted *ExtractedText) {
	if extracted == nil {
		return
	}
	for _, value := range []*string{&extracted.FullText, &extracted.HTML, &extracted.Markdown, &extracted.FirstPage} {
		*value = spacedAmpersandInitialism.ReplaceAllString(*value, "$1&$2")
	}
}

func containsAlphanumeric(text string) bool {
	for _, character := range text {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return true
		}
	}
	return false
}
