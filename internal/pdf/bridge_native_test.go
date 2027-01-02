//go:build pdf_oxide_native && cgo

package pdf

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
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

func TestVectorFigureRenderOmitsLinkAnnotationBorder(t *testing.T) {
	content := linkedVectorNativePDF()
	document, err := OpenDocument(content)
	if err != nil {
		t.Fatalf("open link-annotated vector fixture: %v", err)
	}
	defer document.Close()

	reader, ok := document.reader.(nativeDocument)
	if !ok {
		t.Fatal("native PDF reader was not installed")
	}
	annotations, err := reader.document.Annotations(0)
	if err != nil || len(annotations) != 1 || annotations[0].Subtype != "Link" || annotations[0].BorderWidth != 6 {
		t.Fatalf("link annotation fixture = %#v, %v", annotations, err)
	}

	layout, err := document.ExtractPage(0)
	if err != nil {
		t.Fatalf("extract vector fixture text: %v", err)
	}
	budget := &ImageBudget{}
	images, err := document.ExtractPageImages(0, textLinesToStyledLines(layout.Lines), budget)
	if err != nil || len(images) != 1 {
		t.Fatalf("extract vector figure = %#v, %v", images, err)
	}
	markup, found := strings.CutPrefix(images[0].HTML, `<img src="data:image/jpeg;base64,`)
	if !found {
		t.Fatalf("vector figure markup = %q", images[0].HTML)
	}
	encoded, _, found := strings.Cut(markup, `" alt="`)
	if !found {
		t.Fatalf("vector figure data URI is malformed: %q", images[0].HTML)
	}
	jpegBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode vector figure data URI: %v", err)
	}
	figure, _, err := image.Decode(bytes.NewReader(jpegBytes))
	if err != nil {
		t.Fatalf("decode vector figure JPEG: %v", err)
	}
	red, green, blue, _ := figure.At(8, figure.Bounds().Dy()/2).RGBA()
	if red < green*2 || red < blue*2 {
		t.Fatalf("vector figure edge contains the green link annotation border: rgba=%04x,%04x,%04x", red, green, blue)
	}
}

func TestNativeStandaloneVectorOnlyPageIsPreservedAsInlineImage(t *testing.T) {
	content := standaloneVectorNativePDF()
	document, err := OpenDocument(content)
	if err != nil {
		t.Fatalf("open standalone vector fixture: %v", err)
	}
	defer document.Close()
	layout, err := document.ExtractPage(0)
	if err != nil {
		t.Fatalf("extract standalone vector page text: %v", err)
	}
	images, err := document.ExtractPageImages(0, textLinesToStyledLines(layout.Lines), &ImageBudget{})
	if err != nil || len(images) != 1 || !strings.Contains(images[0].HTML, "data:image/jpeg;base64,") {
		t.Fatalf("standalone vector page images = %#v, %v", images, err)
	}
	encoded, _, ok := strings.Cut(strings.TrimPrefix(images[0].HTML, `<img src="data:image/jpeg;base64,`), `" alt="`)
	if !ok {
		t.Fatalf("standalone vector image data URI is malformed: %q", images[0].HTML)
	}
	jpegBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode standalone vector image: %v", err)
	}
	imageConfig, _, err := image.DecodeConfig(bytes.NewReader(jpegBytes))
	if err != nil || imageConfig.Width != 625 || imageConfig.Height != 417 {
		t.Fatalf("standalone vector image dimensions = %dx%d, %v; want full-page 625x417", imageConfig.Width, imageConfig.Height, err)
	}

	blank, err := OpenDocument(simpleNativePDFPages([]string{"1"}))
	if err != nil {
		t.Fatalf("open blank page-number fixture: %v", err)
	}
	defer blank.Close()
	blankLayout, err := blank.ExtractPage(0)
	if err != nil {
		t.Fatalf("extract blank page-number text: %v", err)
	}
	blankImages, err := blank.ExtractPageImages(0, textLinesToStyledLines(blankLayout.Lines), &ImageBudget{})
	if err != nil || len(blankImages) != 0 {
		t.Fatalf("blank page-number images = %#v, %v; want none", blankImages, err)
	}
}

func standaloneVectorNativePDF() []byte {
	stream := strings.Join([]string{
		"q 0.1 0.4 0.8 rg 20 60 260 100 re f Q",
		"BT /F1 12 Tf 145 20 Td (1) Tj ET",
	}, "\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream)+1, stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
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

func linkedVectorNativePDF() []byte {
	stream := strings.Join([]string{
		"q 1 0 0 rg 20 60 260 100 re f Q",
		"BT /F1 12 Tf 20 180 Td (Text above figure) Tj ET",
		"BT /F1 12 Tf 20 20 Td (Text below figure) Tj ET",
	}, "\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Resources << /Font << /F1 6 0 R >> >> /Contents 4 0 R /Annots [5 0 R] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream)+1, stream),
		"<< /Type /Annot /Subtype /Link /Rect [20 60 280 160] /Border [0 0 6] /C [0 1 0] /A << /Type /Action /S /URI /URI (https://example.test/vector) >> >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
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

func TestNativeOrangeQuoteRuleMarksOnlyOrangeLine(t *testing.T) {
	document, err := OpenDocument(orangeAndBlueRulesNativePDF())
	if err != nil {
		t.Fatalf("open colored quote rule fixture: %v", err)
	}
	defer document.Close()

	lines := []StyledLine{
		testStyledLine("orange quote", 12, 24, 150, false, false),
		testStyledLine("blue rule text", 12, 64, 150, false, false),
		testStyledLine("outside text", 12, 100, 180, false, false),
	}
	lines[0].Y, lines[1].Y, lines[2].Y = 95, 145, 35
	if _, err := document.ExtractPageImages(0, lines, &ImageBudget{}); err != nil {
		t.Fatalf("extract colored quote rules: %v", err)
	}
	if !lines[0].QuoteMember || lines[1].QuoteMember || lines[2].QuoteMember {
		t.Fatalf("quote rule membership = [%t %t %t], want [true false false]", lines[0].QuoteMember, lines[1].QuoteMember, lines[2].QuoteMember)
	}
}

func orangeAndBlueRulesNativePDF() []byte {
	stream := strings.Join([]string{
		"q 0.94 0.55 0.39 rg 20 80 3 30 re f Q",
		"q 0 0 1 rg 60 130 3 30 re f Q",
	}, "\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Resources << >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream)+1, stream),
	}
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
