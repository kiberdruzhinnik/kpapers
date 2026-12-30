package pdf

import (
	"os"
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

func TestPDFPipelineRevisionAndNativeFixtureProcessing(t *testing.T) {
	if got := CacheFingerprint("source-md5"); got != "pdf-text-v60:pdf_oxide:source-md5" {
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
