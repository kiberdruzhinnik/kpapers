//go:build pdf_oxide_native && cgo

package pdf

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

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
