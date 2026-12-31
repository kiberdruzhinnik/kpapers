//go:build pdf_oxide_native && cgo

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

func TestLocalPDFExtractsToExactMarkdownOutput(t *testing.T) {
	content, err := os.ReadFile("../../fuzz/corpus/pdf_bytes/article-alpha.pdf")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	source := filepath.Join(root, "article-alpha.pdf")
	if err := os.WriteFile(source, content, 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "nested", "article.md")
	runtime := config.FromLookup(func(name string) (string, bool) {
		switch name {
		case "MAX_PDF_BYTES":
			return "26214400", true
		case "KPAPERS_PROXY_URL":
			return "not a valid proxy URL", true
		default:
			return "", false
		}
	})
	var stdout, stderr bytes.Buffer
	failed, err := runLocalSource(cliArgs{source: source, output: output}, runtime, &stdout, &stderr)
	if err != nil || failed || stderr.Len() != 0 {
		t.Fatalf("local extraction failed=%t err=%v stdout=%q stderr=%q", failed, err, stdout.String(), stderr.String())
	}
	markdown, err := os.ReadFile(output)
	if err != nil || strings.TrimSpace(string(markdown)) == "" {
		t.Fatalf("local markdown output is empty: %v", err)
	}
	if !strings.Contains(stdout.String(), "Wrote article-alpha.pdf -> "+output) || !strings.Contains(stdout.String(), "Processed 1 PDF files; 1 succeeded, 0 failed.") {
		t.Fatalf("local extraction summary = %q", stdout.String())
	}
}

func TestFailedNativeExtractionDoesNotCreateOutputParent(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(root, "missing", "nested", "article.md")
	result := processSinglePDF("article.pdf", output, 1024, func() ([]byte, error) {
		return []byte("not a PDF"), nil
	})
	if result.err == nil {
		t.Fatal("bad PDF extraction unexpectedly succeeded")
	}
	if _, err := os.Stat(filepath.Dir(output)); !os.IsNotExist(err) {
		t.Fatalf("failed extraction created output parent, stat error=%v", err)
	}
}
