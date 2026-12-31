package support

import (
	"archive/zip"
	"bytes"
	"io"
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

func TestCheckZipGoldenComparesEntryNamesAndContents(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.zip")
	expected := testZip(t, zip.Deflate, "alpha\nbeta\n")
	if err := os.WriteFile(path, expected, 0o600); err != nil {
		t.Fatal(err)
	}
	actual := testZip(t, zip.Store, "alpha\nbeta\n")
	if bytes.Equal(expected, actual) {
		t.Fatal("test ZIPs unexpectedly have identical raw representations")
	}
	if err := CheckZipGolden(path, actual); err != nil {
		t.Fatalf("equivalent ZIP entries mismatch: %v", err)
	}
	changed := testZip(t, zip.Store, "alpha\nBETA\n")
	if err := CheckZipGolden(path, changed); err == nil || !strings.Contains(err.Error(), "first difference at line 2") {
		t.Fatalf("changed ZIP entry error = %v", err)
	}
}

func testZip(t *testing.T, method uint16, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.CreateHeader(&zip.FileHeader{Name: "nested/file.txt", Method: method})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return append([]byte(nil), buffer.Bytes()...)
}
