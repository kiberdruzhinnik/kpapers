//go:build pdf_oxide_native && cgo

package pdf

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestNativeFixturePDFLineTextConsistency(t *testing.T) {
	if err := Initialize(); err != nil {
		t.Fatal(err)
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate PDF fixture root")
	}
	fixtureRoot := filepath.Join(filepath.Dir(source), "..", "..", "tests", "fixtures")
	paths := make([]string, 0)
	if err := filepath.WalkDir(fixtureRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".pdf") {
			paths = append(paths, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		t.Fatal("no PDF fixture files were found")
	}

	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			document, err := OpenDocument(content)
			if err != nil {
				t.Fatalf("open fixture: %v", err)
			}
			defer document.Close()
			pageCount, err := document.PageCount()
			if err != nil {
				t.Fatalf("read page count: %v", err)
			}
			for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
				layout, err := document.ExtractPage(pageIndex)
				if err != nil {
					t.Fatalf("extract page %d: %v", pageIndex+1, err)
				}
				if layout.Consistency.MissingCharacters != 0 {
					t.Errorf("page %d lost %d characters after fallback", pageIndex+1, layout.Consistency.MissingCharacters)
				}
			}
		})
	}
}
