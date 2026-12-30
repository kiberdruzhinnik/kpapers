//go:build pdf_oxide_native && cgo

package pdf

import (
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
