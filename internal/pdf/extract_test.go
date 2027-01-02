package pdf

import (
	"strings"
	"testing"
)

func TestPDFEntryPointRejectsOversizeAndNonPDFBeforeParsing(t *testing.T) {
	if _, err := ExtractPDF([]byte("not a pdf"), 1024); err == nil || err.Error() != "source is not a PDF file" {
		t.Fatalf("non-PDF error = %v", err)
	}
	if _, err := ExtractPDF([]byte("%PDF-too-large"), 4); err == nil || err.Error() != "PDF exceeds configured size limit" {
		t.Fatalf("oversize error = %v", err)
	}
}

func TestValidatePageTreeRootRejectsMalformedKidReferences(t *testing.T) {
	valid := []byte("%PDF-1.4\n2 0 obj\n<< /Type /Pages /Kids [3 0 R % comment\n4 0 R] /Count 2 >>\nendobj\n")
	if err := validatePageTreeRoot(valid); err != nil {
		t.Fatalf("valid page tree error = %v", err)
	}
	malformed := []byte("%PDF-1.4\n2 0 obj\n<< /Type /Pages /Kids [3 0ICA-O0 R 4 0 R] /Count 2 >>\nendobj\n")
	if err := validatePageTreeRoot(malformed); err == nil {
		t.Fatal("malformed page tree kid reference was accepted")
	}
}

func TestFinalizePagesRemovesAdsBeforePageLabelsAndPreservesOriginalCount(t *testing.T) {
	pages := [][]StyledLine{
		{siteTestLine("КУПЛЕНО НА", 12, 0, 100), siteTestLine("skladchik.ORG", 12, 0, 80)},
		{siteTestLine("1", 10, 0, 700), siteTestLine("Article title", 22, 10, 650), siteTestLine("Article body remains.", 12, 10, 600)},
	}
	images := [][]PositionedImage{{{HTML: "ad image"}}, {{HTML: "article image"}}}
	extracted, err := finalizePagesWithImages(pages, images, 2)
	if err != nil {
		t.Fatal(err)
	}
	if extracted.PageCount != 2 || strings.Contains(extracted.FullText, "КУПЛЕНО НА") || strings.Contains(extracted.FullText, "skladchik.ORG") || strings.Contains(extracted.FullText, "\n1\n") {
		t.Fatalf("finalized extraction did not remove the ad/page label: %#v", extracted)
	}
	if !strings.Contains(extracted.FullText, "Article title") || !strings.Contains(extracted.FullText, "Article body remains.") || strings.Contains(extracted.HTML, "ad image") {
		t.Fatalf("article content was lost or ad image leaked: %#v", extracted)
	}
}

func TestFinalizePagesRejectsNoUsableNativeText(t *testing.T) {
	if _, err := finalizePagesWithImages([][]StyledLine{{siteTestLine("---", 12, 0, 100)}}, nil, 1); err == nil || err.Error() != "PDF contains no usable native text" {
		t.Fatalf("no-text error = %v", err)
	}
}

func TestFinalizedExtractionPreservesSourceSpellingAcrossOutputs(t *testing.T) {
	line := siteTestLine("посвоему, мини-холлинг", 12, 0, 100)
	line.Runs[0].Bold = true
	extracted, err := finalizePagesWithImages([][]StyledLine{{line}}, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	source := "посвоему, мини-холлинг"
	if extracted.FullText != source || extracted.FirstPage != source || extracted.HTML != "<p><strong>"+source+"</strong></p>" || extracted.Markdown != "**"+source+"**" {
		t.Fatalf("source spelling changed across extraction formats: %#v", extracted)
	}
}

func TestNormalizeAmpersandInitialisms(t *testing.T) {
	content := "S& P, E& Y, M& A; A & B; S& p; two  spaces."
	expected := "S&P, E&Y, M&A; A & B; S& p; two  spaces."
	extracted := ExtractedText{
		FullText:  content,
		FirstPage: content,
		HTML:      "<p>" + content + "</p>",
		Markdown:  content,
	}
	normalizeAmpersandInitialisms(&extracted)

	for name, got := range map[string]string{
		"full text":  extracted.FullText,
		"first page": extracted.FirstPage,
		"HTML":       extracted.HTML,
		"Markdown":   extracted.Markdown,
	} {
		want := expected
		if name == "HTML" {
			want = "<p>" + expected + "</p>"
		}
		if got != want {
			t.Errorf("normalized %s = %q, want %q", name, got, want)
		}
	}
}

func TestCacheFingerprintContainsNativeEngineAndCurrentPipelineRevision(t *testing.T) {
	const source = "source-md5"
	if got, want := CacheFingerprint(source), "pdf-text-v63:pdf_oxide:"+source; got != want {
		t.Fatalf("CacheFingerprint() = %q, want %q", got, want)
	}
}
