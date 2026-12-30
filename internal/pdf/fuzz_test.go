package pdf

import (
	"os"
	"testing"
)

func FuzzPDFBytes(f *testing.F) {
	for _, name := range []string{
		"article-alpha.pdf",
		"cmap-invalid-utf8.pdf",
		"malformed.pdf",
		"oversized.pdf",
		"sponsr.pdf",
		"truncated.pdf",
		"utf8_obj_boundary_crash",
	} {
		content, err := os.ReadFile("../../fuzz/corpus/pdf_bytes/" + name)
		if err == nil {
			f.Add(content)
		}
	}
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, content []byte) {
		if len(content) > 2*1024*1024 {
			t.Skip()
		}
		_, _ = ExtractPDF(content, 2*1024*1024)
	})
}
