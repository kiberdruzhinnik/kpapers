//go:build pdf_oxide_native && cgo

package pdf

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestPDFPipelineRevisionAndNativeFixtureProcessing(t *testing.T) {
	if got := CacheFingerprint("source-md5"); got != "pdf-text-v63:pdf_oxide:source-md5" {
		t.Fatalf("cache fingerprint = %q", got)
	}
	content, err := os.ReadFile("../../tests/fixtures/snmi-publication-metadata/2026-12-04-skladchik.pdf")
	if err != nil {
		t.Fatal(err)
	}
	extracted, classification, err := ProcessPDF("2026-12-04 [skladchik.org].pdf", content, 25*1024*1024, OutputPublication)
	if err != nil {
		t.Fatal(err)
	}
	if extracted.PageCount <= 0 || extracted.FullText == "" || extracted.HTML == "" || extracted.Markdown == "" {
		t.Fatalf("fixture output was incomplete: %#v", extracted)
	}
	if classification != "publish" || strings.Contains(extracted.FullText, "04.12.2026 12:12") || strings.Contains(extracted.HTML, "04.12.2026 12:12") {
		t.Fatalf("publication cleanup/classification mismatch: classification=%q output=%#v", classification, extracted)
	}
}

func TestNativeSkladchikInlinePurchaseFixtureCleanup(t *testing.T) {
	content, err := os.ReadFile("testdata/skladchik-chrome/20270101-vasiliy.pdf")
	if err != nil {
		t.Fatal(err)
	}
	const filename = "20270101 Василий из колена Данова гордо побеждает Россию на рассвете жатвы [skladchik.org].pdf"
	extracted, classification, err := ProcessPDF(filename, content, 25*1024*1024, OutputPublication)
	if err != nil {
		t.Fatal(err)
	}
	if classification != "publish" {
		t.Fatalf("classification = %q, want publish", classification)
	}
	for _, text := range []string{extracted.FullText, extracted.HTML, extracted.Markdown} {
		for _, banned := range []string{"Этот курс приобретен", "sklad.ch/8tG7BCV", "01 янв 08:30"} {
			if strings.Contains(text, banned) {
				t.Fatalf("banned fragment %q survived in output", banned)
			}
		}
	}
	const title = "Василий из колена Данова гордо побеждает Россию на рассвете жатвы"
	if !strings.HasPrefix(extracted.HTML, "<h2>") || !strings.Contains(strings.SplitN(extracted.HTML, "</h2>", 2)[0], title) {
		t.Fatalf("published HTML does not start with the article h2 title: %q", extracted.HTML[:200])
	}
	titleEnd := strings.Index(extracted.HTML, "</h2>")
	leadAt := strings.Index(extracted.HTML, "Пятница, ув. друзья.")
	if titleEnd < 0 || leadAt <= titleEnd {
		t.Fatalf("article lead does not follow title heading: %q", extracted.HTML[:400])
	}
}

func TestNativeSkladchikTextlessSeparatorPageDoesNotEmitImage(t *testing.T) {
	content, err := os.ReadFile("testdata/skladchik-chrome/20270102-khristiane.pdf")
	if err != nil {
		t.Fatal(err)
	}
	extracted, err := ExtractPDF(content, 25*1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(extracted.Markdown, "<img") || strings.Contains(extracted.HTML, "<img") {
		t.Fatal("textless separator page fallback image survived in extracted output")
	}
	if !strings.HasSuffix(strings.TrimSpace(extracted.Markdown), "Итак по плодам их узна́ете их_».") {
		t.Fatalf("Markdown does not end with the final article quote: %q", extracted.Markdown[max(0, len(extracted.Markdown)-200):])
	}
}

func TestNativeRussianListPreservesYahooURLText(t *testing.T) {
	content, err := os.ReadFile("../../tests/fixtures/pdf-image-extraction/2026-11-05-russian-list.pdf")
	if err != nil {
		t.Fatal(err)
	}
	extracted, _, err := ProcessPDF("russian-list.pdf", content, 25*1024*1024, OutputPublication)
	if err != nil {
		t.Fatalf("extract Russian list fixture: %v", err)
	}
	const expected = "finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"
	if strings.Contains(extracted.FullText, expected) {
		return
	}

	document, err := OpenDocument(content)
	if err != nil {
		t.Fatalf("open Russian list fixture for diagnostics: %v", err)
	}
	defer document.Close()
	var diagnostic []string
	reader, ok := document.reader.(nativeDocument)
	if !ok {
		t.Fatal("native PDF reader was not installed")
	}
	pageCount, err := document.PageCount()
	if err != nil {
		t.Fatalf("read Russian list page count: %v", err)
	}
	for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
		page, err := document.ExtractPage(pageIndex)
		if err != nil {
			t.Fatalf("extract Russian list page %d: %v", pageIndex+1, err)
		}
		var links []string
		annotations, annotationErr := reader.document.Annotations(pageIndex)
		if annotationErr == nil {
			for _, annotation := range annotations {
				if annotation.LinkURI != "" {
					links = append(links, fmt.Sprintf("%s @ (%g,%g,%g,%g)", annotation.LinkURI, annotation.X, annotation.Y, annotation.Width, annotation.Height))
				}
			}
		} else {
			links = append(links, "annotation read failed: "+annotationErr.Error())
		}
		for lineIndex, line := range page.Lines {
			if strings.Contains(strings.ToLower(line.Text), "yahoo") {
				start := max(0, lineIndex-1)
				end := min(len(page.Lines), lineIndex+2)
				lowY, highY := line.BBox.Y, line.BBox.Bottom()
				for nearby := start; nearby < end; nearby++ {
					current := page.Lines[nearby]
					lowY = min(lowY, current.BBox.Y)
					highY = max(highY, current.BBox.Bottom())
					words := make([]string, 0, len(current.Words))
					for _, word := range current.Words {
						words = append(words, word.Text)
					}
					diagnostic = append(diagnostic, fmt.Sprintf("page %d line %q words %q", pageIndex+1, current.Text, words))
				}
				if len(links) > 0 {
					diagnostic = append(diagnostic, fmt.Sprintf("page %d PDF annotations %q", pageIndex+1, links))
				} else {
					diagnostic = append(diagnostic, fmt.Sprintf("page %d PDF annotations: none", pageIndex+1))
				}
				if rawLines, rawErr := reader.document.ExtractTextLines(pageIndex); rawErr == nil {
					var matched []string
					for _, rawLine := range rawLines {
						if strings.Contains(strings.ToLower(rawLine.Text), "yahoo") || strings.Contains(rawLine.Text, "proposal-0055") {
							matched = append(matched, fmt.Sprintf("%q @ (%g,%g,%g,%g)", rawLine.Text, rawLine.X, rawLine.Y, rawLine.Width, rawLine.Height))
						}
					}
					diagnostic = append(diagnostic, fmt.Sprintf("page %d raw lines %q", pageIndex+1, matched))
				}
				if rawWords, rawErr := reader.document.ExtractWords(pageIndex); rawErr == nil {
					var matched []string
					for _, word := range rawWords {
						if word.Y >= lowY && word.Y <= highY && word.X >= 150 && word.X <= 470 {
							matched = append(matched, fmt.Sprintf("%q @ (%g,%g)", word.Text, word.X, word.Y))
						}
					}
					diagnostic = append(diagnostic, fmt.Sprintf("page %d raw words %q", pageIndex+1, matched))
				}
				if rawChars, rawErr := reader.document.ExtractChars(pageIndex); rawErr == nil {
					var chars strings.Builder
					for _, character := range rawChars {
						if character.Y >= lowY && character.Y <= highY && character.X >= 150 && character.X <= 470 {
							chars.WriteRune(character.Char)
						}
					}
					diagnostic = append(diagnostic, fmt.Sprintf("page %d raw chars %q", pageIndex+1, chars.String()))
				}
				if plainText, textErr := reader.document.ExtractText(pageIndex); textErr == nil {
					lower := strings.ToLower(plainText)
					if index := strings.Index(lower, "yahoo"); index >= 0 {
						start, end := max(0, index-80), min(len(plainText), index+200)
						diagnostic = append(diagnostic, fmt.Sprintf("page %d plain text URL context %q", pageIndex+1, plainText[start:end]))
					}
				}
				if structured, structuredErr := reader.document.ExtractStructured(pageIndex); structuredErr == nil {
					lower := strings.ToLower(structured)
					if index := strings.Index(lower, "yahoo"); index >= 0 {
						start, end := max(0, index-80), min(len(structured), index+200)
						diagnostic = append(diagnostic, fmt.Sprintf("page %d structured URL context %q", pageIndex+1, structured[start:end]))
					}
				}
			}
		}
	}
	t.Fatalf("Yahoo URL text changed: expected %q; matching native lines: %s", expected, strings.Join(diagnostic, " | "))
}

func TestNativeRussianListYahooURLRecoveryWithoutAnnotation(t *testing.T) {
	content, err := os.ReadFile("../../tests/fixtures/pdf-image-extraction/2026-11-05-russian-list.pdf")
	if err != nil {
		t.Fatal(err)
	}
	document, err := OpenDocument(content)
	if err != nil {
		t.Fatalf("open Russian list fixture: %v", err)
	}
	defer document.Close()
	reader, ok := document.reader.(nativeDocument)
	if !ok {
		t.Fatal("native PDF reader was not installed")
	}

	const expected = "finance.yahoo.com/news/france-approves-proposal-0055-161418750.html"
	pageCount, err := document.PageCount()
	if err != nil {
		t.Fatalf("read Russian list page count: %v", err)
	}
	for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
		markdown, err := reader.document.ToMarkdown(pageIndex)
		if err != nil {
			t.Fatalf("read page %d native Markdown: %v", pageIndex+1, err)
		}
		if !strings.Contains(markdown, expected) {
			continue
		}
		sourcePage, err := reader.recovery.sourcePage(content, pageIndex)
		if err != nil {
			t.Fatalf("decode source page %d: %v", pageIndex+1, err)
		}
		var sourceGlyphText strings.Builder
		for _, glyph := range sourcePage.Glyphs {
			sourceGlyphText.WriteString(glyph.Text)
		}
		if strings.Contains(string(compactRunes([]rune(sourcePage.Text()))), expected) ||
			strings.Contains(string(compactRunes([]rune(sourceGlyphText.String()))), expected) {
			t.Fatalf("test fixture no longer exercises the same-font URL mapping loss on page %d", pageIndex+1)
		}
		replacementFound := false
		rawChars, err := reader.document.ExtractChars(pageIndex)
		if err != nil {
			t.Fatalf("read page %d native characters: %v", pageIndex+1, err)
		}
		for _, character := range rawChars {
			if character.Char == '\uFFFD' {
				replacementFound = true
				break
			}
		}
		if !replacementFound {
			t.Fatalf("source URL page %d no longer has the native glyph-mapping failure this test covers", pageIndex+1)
		}
		annotations, err := reader.document.Annotations(pageIndex)
		if err != nil {
			t.Fatalf("read page %d annotations: %v", pageIndex+1, err)
		}
		for _, annotation := range annotations {
			if annotation.LinkURI != "" {
				t.Fatalf("source URL page %d unexpectedly has link annotation %q", pageIndex+1, annotation.LinkURI)
			}
		}
		extracted, _, err := ProcessPDF("russian-list.pdf", content, 25*1024*1024, OutputPublication)
		if err != nil {
			t.Fatalf("process Russian list fixture: %v", err)
		}
		if !strings.Contains(extracted.FullText, expected) {
			t.Fatalf("same-PDF recovery did not restore %q without a link annotation: %q", expected, extracted.FullText)
		}
		return
	}
	t.Fatalf("native Markdown extraction did not retain the expected URL destination %q", expected)
}

func recoveryTestExcerpt(value, needle string) string {
	lower := strings.ToLower(value)
	index := strings.Index(lower, strings.ToLower(needle))
	if index < 0 {
		return "<not present>"
	}
	start, end := max(0, index-60), min(len(value), index+180)
	return value[start:end]
}

func TestMalformedPDFCorpusReturnsWithoutPanicking(t *testing.T) {
	for _, fixture := range []struct {
		name    string
		wantErr bool
	}{
		{name: "cmap-invalid-utf8.pdf", wantErr: true},
		{name: "utf8_obj_boundary_crash"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			content, err := os.ReadFile("../../fuzz/corpus/pdf_bytes/" + fixture.name)
			if err != nil {
				t.Fatal(err)
			}
			_, err = ExtractPDF(content, 2*1024*1024)
			if fixture.wantErr && err == nil {
				t.Fatal("malformed PDF unexpectedly extracted successfully")
			}
		})
	}
}

func TestNativeExtractionKeepsPageOrderAndSafeHTML(t *testing.T) {
	extracted, err := ExtractPDF(simpleNativePDFPages([]string{"First page text", "Second page text"}), 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	if extracted.PageCount != 2 || !strings.Contains(extracted.FullText, "First page text") || !strings.Contains(extracted.FullText, "Second page text") || strings.Index(extracted.FullText, "First page text") > strings.Index(extracted.FullText, "Second page text") {
		t.Fatalf("native page order/text = %#v", extracted)
	}
	if !strings.Contains(extracted.HTML, "First page text") || !strings.Contains(extracted.HTML, "Second page text") || strings.Contains(extracted.HTML, "<script") {
		t.Fatalf("native safe HTML = %s", extracted.HTML)
	}
}

func TestNativeExtractionWithoutTextLayerFailsWithoutOCR(t *testing.T) {
	if _, err := ExtractPDF(simpleNativePDFPages([]string{""}), 1024*1024); err == nil || !strings.Contains(err.Error(), "no usable native text") {
		t.Fatalf("empty native text error = %v", err)
	}
}

func simpleNativePDFPages(texts []string) []byte {
	fontID := 3 + 2*len(texts)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", nativePageReferences(len(texts)), len(texts)),
	}
	for index, text := range texts {
		pageID := 3 + 2*index
		contentID := pageID + 1
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", fontID, contentID),
			nativePDFStream(text),
		)
	}
	objects = append(objects, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	var output strings.Builder
	output.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(objects))
	for index, object := range objects {
		offsets = append(offsets, output.Len())
		fmt.Fprintf(&output, "%d 0 obj\n%s\nendobj\n", index+1, object)
	}
	xref := output.Len()
	fmt.Fprintf(&output, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&output, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&output, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(output.String())
}

func nativePageReferences(count int) string {
	references := make([]string, 0, count)
	for index := 0; index < count; index++ {
		references = append(references, fmt.Sprintf("%d 0 R", 3+2*index))
	}
	return strings.Join(references, " ")
}

func nativePDFStream(text string) string {
	content := "q Q"
	if text != "" {
		text = strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(text)
		content = fmt.Sprintf("BT /F1 12 Tf 50 700 Td (%s) Tj ET", text)
	}
	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content)+1, content)
}
