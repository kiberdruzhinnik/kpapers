package services

import "testing"

func TestNativePDFProcessorUsesCurrentRevisionFingerprintAndRejectsBadPDF(t *testing.T) {
	processor := NativePDFProcessor{}
	if got := processor.CacheFingerprint("source-md5"); got != "pdf-text-v63:pdf_oxide:source-md5" {
		t.Fatalf("processor fingerprint = %q", got)
	}
	if _, err := processor.ProcessPDF("article.pdf", []byte("not a PDF"), 1024, OutputPublication); err == nil || err.Error() != "source is not a PDF file" {
		t.Fatalf("processor PDF error = %v", err)
	}
}
