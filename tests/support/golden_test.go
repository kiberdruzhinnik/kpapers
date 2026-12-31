package support

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffReportIdentifiesTextAndBinaryDifferences(t *testing.T) {
	if got := DiffReport([]byte("alpha\nbeta\n"), []byte("alpha\nbeta\n")); got != "" {
		t.Fatalf("identical diff report = %q", got)
	}
	text := DiffReport([]byte("alpha\nbeta\ngamma\n"), []byte("alpha\nBETA\ngamma\n"))
	for _, want := range []string{"first difference at line 2", "-      2  beta", "+      2  BETA"} {
		if !strings.Contains(text, want) {
			t.Errorf("text diff %q does not contain %q", text, want)
		}
	}
	trailing := DiffReport([]byte("same\n"), []byte("same"))
	if !strings.Contains(trailing, "expected 2 lines, actual 1 lines") || !strings.Contains(trailing, "first difference at line 2") {
		t.Fatalf("trailing newline diff = %q", trailing)
	}
	binary := DiffReport([]byte{0xff, 0, 1}, []byte{0xff, 0, 2})
	if !strings.Contains(binary, "byte offset 2") {
		t.Fatalf("binary diff = %q", binary)
	}
}

func TestCheckGoldenReportsDifferencesAndMissingFiles(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckGolden(path, []byte("alpha\nbeta\n")); err != nil {
		t.Fatalf("identical golden mismatch: %v", err)
	}
	if err := CheckGolden(path, []byte("alpha\nBETA\n")); err == nil || !strings.Contains(err.Error(), "golden mismatch for") || !strings.Contains(err.Error(), "UPDATE_GOLDEN=1") {
		t.Fatalf("changed golden error = %v", err)
	}
	missing := filepath.Join(root, "missing.txt")
	if err := CheckGolden(missing, []byte("anything")); err == nil || !strings.Contains(err.Error(), "missing golden file") {
		t.Fatalf("missing golden error = %v", err)
	}
}
