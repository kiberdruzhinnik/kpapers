//go:build pdf_oxide_native && cgo

package pdf

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	goldensupport "github.com/kiberdruzhinnik/kpapers/tests/support"
)

const goldenReportMaximumPDFBytes = 25 * 1024 * 1024

var goldenImageDataURI = regexp.MustCompile(`data:image/[^;]+;base64,[A-Za-z0-9+/=]+`)
var goldenImageMarkup = regexp.MustCompile(`<img src="data:image/[^"]+" alt="" width="([0-9]+)" height="([0-9]+)" style="[^"]*">`)

type goldenReportFixture struct {
	Path     string `json:"path"`
	Filename string `json:"filename"`
}

type goldenReportEntry struct {
	Fixture               string   `json:"fixture"`
	PageCountBaseline     int      `json:"page_count_baseline"`
	PageCountGo           int      `json:"page_count_go"`
	TextChangedLines      int      `json:"text_changed_lines"`
	FirstPageChangedLines int      `json:"first_page_changed_lines"`
	MarkdownChangedLines  int      `json:"markdown_changed_lines"`
	HTMLStructureChanged  bool     `json:"html_structure_changed"`
	ImageCountBaseline    int      `json:"image_count_baseline"`
	ImageCountGo          int      `json:"image_count_go"`
	InlineImageBytesOld   int      `json:"inline_image_payload_bytes_baseline"`
	InlineImageBytesGo    int      `json:"inline_image_payload_bytes_go"`
	EncryptedPDF          bool     `json:"encrypted_pdf"`
	AdMarkerCountBaseline int      `json:"skladchik_ad_markers_baseline"`
	AdMarkerCountGo       int      `json:"skladchik_ad_markers_go"`
	Categories            []string `json:"categories"`
}

func TestNativePDFGoldenDiffReport(t *testing.T) {
	fixtures := []goldenReportFixture{
		{Path: "pdf-bold-formatting/dark-enlighteners-feudalism-again.pdf", Filename: "20250310 - Тёмные Просветители требуют Сделать Россию Феодальной Снова.pdf"},
		{Path: "pdf-hyphen-reconstruction/20250514-khrustalny-drakon.pdf", Filename: "20250514 - Хрустальный дракон объясняет, почему СМИ вынуждены врать.pdf"},
		{Path: "pdf-image-extraction/2026-11-05-russian-list.pdf", Filename: "2026.11.05 192688 [Новостной деск] Апдейты по бумагам «Русского списка» [skladchik.org].pdf"},
		{Path: "pdf-image-extraction/2026-11-19-crimean-bridge.pdf", Filename: "2026.11.19 195811 [Новостной деск] Последствия ударов по Крымскому мосту [skladchik.org].pdf"},
		{Path: "pdf-page-continuations/reuters-imagearium-20250513.pdf", Filename: "20250513 - Изображариум доктора Рёйтерса верно служит империи амнезий.pdf"},
		{Path: "pdf-page-leaks/evangelie-three-management-errors.pdf", Filename: "evangelie-three-management-errors.pdf"},
		{Path: "snmi-publication-metadata/2026-11-05-skladchik.pdf", Filename: "2026-11-05 [skladchik.org].pdf"},
		{Path: "snmi-publication-metadata/2026-12-04-skladchik.pdf", Filename: "2026-12-04 [skladchik.org].pdf"},
		{Path: "sponsr-trailing-promotion/crimsonanalytics.pdf", Filename: "crimsonanalytics.pdf"},
		{Path: "sponsr-trailing-promotion/old-money-faq.pdf", Filename: "old-money-faq.pdf"},
	}

	fixtureRoot := filepath.Join("..", "..", "tests", "fixtures")
	baselineRoot := filepath.Join("..", "..", "testdata", "baseline", "pdf", "extraction")
	if got, want := collectPDFGoldenInputs(t, fixtureRoot), fixturePaths(fixtures); !equalStrings(got, want) {
		t.Fatalf("PDF golden manifest coverage mismatch: discovered=%v manifest=%v", got, want)
	}

	entries := make([]goldenReportEntry, 0, len(fixtures))
	var details strings.Builder
	for _, fixture := range fixtures {
		content, err := os.ReadFile(filepath.Join(fixtureRoot, filepath.FromSlash(fixture.Path)))
		if err != nil {
			t.Fatalf("read fixture %s: %v", fixture.Path, err)
		}
		extracted, classification, err := ProcessPDF(fixture.Filename, content, goldenReportMaximumPDFBytes, OutputPublication)
		if err != nil {
			t.Fatalf("fixture %s failed with an unexpected engine error: %v", fixture.Path, err)
		}
		if outputDir := os.Getenv("PDF_GOLDEN_OUTPUT_DIR"); outputDir != "" {
			writeGoGoldenCandidates(t, outputDir, fixture.Path, extracted, classification)
		}
		for name, contents := range goGoldenOutputs(extracted, classification) {
			goldenName := filepath.Join("extraction", strings.TrimSuffix(fixture.Path, ".pdf"), name)
			if err := goldensupport.CheckGolden(goldensupport.GoldenPath(goldenName), []byte(contents)); err != nil {
				t.Errorf("fixture %s: %v", fixture.Path, err)
			}
		}

		goldenDir := filepath.Join(baselineRoot, filepath.FromSlash(strings.TrimSuffix(fixture.Path, ".pdf")))
		baselineText := readGoldenReportFile(t, goldenDir, "extracted.txt")
		baselineFirstPage := readGoldenReportFile(t, goldenDir, "first-page.txt")
		baselineHTML := readGoldenReportFile(t, goldenDir, "sanitized.html")
		baselineMarkdown := readGoldenReportFile(t, goldenDir, "markdown.md")
		baselineClassification := strings.TrimSpace(readGoldenReportFile(t, goldenDir, "classification.txt"))
		baselinePages, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(readGoldenReportFile(t, goldenDir, "metadata.txt")), "page_count="))
		if err != nil {
			t.Fatalf("parse baseline page count for %s: %v", fixture.Path, err)
		}

		entry := goldenReportEntry{
			Fixture:               fixture.Path,
			PageCountBaseline:     baselinePages,
			PageCountGo:           extracted.PageCount,
			TextChangedLines:      changedGoldenLines(baselineText, extracted.FullText),
			FirstPageChangedLines: changedGoldenLines(baselineFirstPage, extracted.FirstPage),
			MarkdownChangedLines:  changedGoldenLines(baselineMarkdown, extracted.Markdown),
			HTMLStructureChanged:  normalizeGoldenImageData(baselineHTML) != normalizeGoldenImageData(extracted.HTML),
			ImageCountBaseline:    len(goldenImageDataURI.FindAllString(baselineHTML, -1)),
			ImageCountGo:          len(goldenImageDataURI.FindAllString(extracted.HTML, -1)),
			InlineImageBytesOld:   goldenImagePayloadBytes(baselineHTML),
			InlineImageBytesGo:    goldenImagePayloadBytes(extracted.HTML),
			EncryptedPDF:          strings.Contains(string(content), "/Encrypt"),
			AdMarkerCountBaseline: countSkladchikAdMarkers(baselineText),
			AdMarkerCountGo:       countSkladchikAdMarkers(extracted.FullText),
		}
		if baselineClassification != classification {
			entry.Categories = append(entry.Categories, "promotion classification")
		}
		if entry.TextChangedLines > 0 || entry.FirstPageChangedLines > 0 {
			if entry.EncryptedPDF {
				entry.Categories = append(entry.Categories, "text and possible encrypted page order")
			} else {
				entry.Categories = append(entry.Categories, "text, layout, or page order")
			}
		}
		if entry.HTMLStructureChanged {
			entry.Categories = append(entry.Categories, "HTML structure or styling")
		}
		if entry.ImageCountBaseline != entry.ImageCountGo || entry.InlineImageBytesOld != entry.InlineImageBytesGo {
			entry.Categories = append(entry.Categories, "image placement or pure-Go JPEG encoding")
		}
		if entry.AdMarkerCountBaseline != entry.AdMarkerCountGo {
			entry.Categories = append(entry.Categories, "Skladchik ad-page cleanup")
		}
		appendGoldenFixtureDiffDetails(&details, fixture.Path, baselineText, extracted.FullText,
			baselineFirstPage, extracted.FirstPage, baselineMarkdown, extracted.Markdown,
			baselineHTML, extracted.HTML, entry.InlineImageBytesOld != entry.InlineImageBytesGo)
		entries = append(entries, entry)
	}

	markdown := renderGoldenDiffReport(entries)
	t.Logf("PDF golden comparison covered %d/%d fixture PDFs", len(entries), len(fixtures))
	if outputPath := os.Getenv("PDF_GOLDEN_REPORT_OUTPUT"); outputPath != "" {
		if err := os.WriteFile(outputPath, []byte(markdown), 0o644); err != nil {
			t.Fatalf("write Markdown PDF golden report: %v", err)
		}
		jsonBytes, err := json.MarshalIndent(entries, "", "  ")
		if err != nil {
			t.Fatalf("encode JSON PDF golden report: %v", err)
		}
		if err := os.WriteFile(strings.TrimSuffix(outputPath, filepath.Ext(outputPath))+".json", jsonBytes, 0o644); err != nil {
			t.Fatalf("write JSON PDF golden report: %v", err)
		}
		detailsPath := strings.TrimSuffix(outputPath, filepath.Ext(outputPath)) + "-diff-details.md"
		if err := os.WriteFile(detailsPath, []byte(details.String()), 0o644); err != nil {
			t.Fatalf("write PDF golden diff details: %v", err)
		}
	}
}

func writeGoGoldenCandidates(t *testing.T, outputDir, fixturePath string, extracted ExtractedText, classification string) {
	t.Helper()
	directory := filepath.Join(outputDir, filepath.FromSlash(strings.TrimSuffix(fixturePath, ".pdf")))
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create Go golden candidate directory for %s: %v", fixturePath, err)
	}
	for name, contents := range goGoldenOutputs(extracted, classification) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); err != nil {
			t.Fatalf("write Go golden candidate %s/%s: %v", fixturePath, name, err)
		}
	}
}

func goGoldenOutputs(extracted ExtractedText, classification string) map[string]string {
	return map[string]string{
		"extracted.txt":      extracted.FullText,
		"first-page.txt":     extracted.FirstPage,
		"sanitized.html":     extracted.HTML,
		"markdown.md":        extracted.Markdown,
		"classification.txt": classification,
		"metadata.txt":       fmt.Sprintf("page_count=%d\n", extracted.PageCount),
	}
}

func appendGoldenFixtureDiffDetails(report *strings.Builder, fixture, baselineText, goText, baselineFirstPage, goFirstPage, baselineMarkdown, goMarkdown, baselineHTML, goHTML string, imagePayloadChanged bool) {
	baselineMarkdown = normalizeGoldenImageData(baselineMarkdown)
	goMarkdown = normalizeGoldenImageData(goMarkdown)
	baselineHTML = normalizeGoldenImageData(baselineHTML)
	goHTML = normalizeGoldenImageData(goHTML)
	if baselineText == goText && baselineFirstPage == goFirstPage && baselineMarkdown == goMarkdown && baselineHTML == goHTML && !imagePayloadChanged &&
		equalGoldenImageMetrics(baselineHTML, goHTML) {
		return
	}

	fmt.Fprintf(report, "## `%s`\n\n", fixture)
	appendGoldenLineDiff(report, "Extracted text", baselineText, goText)
	appendGoldenLineDiff(report, "First page", baselineFirstPage, goFirstPage)
	appendGoldenLineDiff(report, "Markdown (image data normalized)", baselineMarkdown, goMarkdown)
	appendGoldenHTMLDiff(report, baselineHTML, goHTML)
	appendGoldenImageMetrics(report, "Rust baseline", baselineHTML)
	appendGoldenImageMetrics(report, "Go output", goHTML)
}

func appendGoldenLineDiff(report *strings.Builder, title, baseline, current string) {
	baselineLines := strings.Split(baseline, "\n")
	currentLines := strings.Split(current, "\n")
	maximum := max(len(baselineLines), len(currentLines))
	differences := 0
	for index := 0; index < maximum; index++ {
		left, right := "<missing>", "<missing>"
		if index < len(baselineLines) {
			left = baselineLines[index]
		}
		if index < len(currentLines) {
			right = currentLines[index]
		}
		if left == right {
			continue
		}
		if differences == 0 {
			fmt.Fprintf(report, "### %s\n\n", title)
		}
		differences++
		if differences > 120 {
			report.WriteString("(diff truncated after 120 changed line positions)\n\n")
			return
		}
		fmt.Fprintf(report, "- line %d: %s\n+ line %d: %s\n", index+1, strconv.Quote(left), index+1, strconv.Quote(right))
	}
	if differences > 0 {
		report.WriteByte('\n')
	}
}

func appendGoldenHTMLDiff(report *strings.Builder, baseline, current string) {
	if baseline == current {
		return
	}
	baselineRunes, currentRunes := []rune(baseline), []rune(current)
	limit := min(len(baselineRunes), len(currentRunes))
	index := 0
	for index < limit && baselineRunes[index] == currentRunes[index] {
		index++
	}
	const radius = 240
	start := max(0, index-radius)
	baselineEnd := min(len(baselineRunes), index+radius)
	currentEnd := min(len(currentRunes), index+radius)
	fmt.Fprintf(report, "### HTML structure/style at first changed position %d\n\n", index+1)
	report.WriteString("Rust baseline snippet:\n\n```text\n")
	report.WriteString(string(baselineRunes[start:baselineEnd]))
	report.WriteString("\n```\n\nGo snippet:\n\n```text\n")
	report.WriteString(string(currentRunes[start:currentEnd]))
	report.WriteString("\n```\n\n")
}

func appendGoldenImageMetrics(report *strings.Builder, title, html string) {
	matches := goldenImageMarkup.FindAllStringSubmatchIndex(html, -1)
	fmt.Fprintf(report, "### %s image order, dimensions, and nearby markup\n\n", title)
	if len(matches) == 0 {
		report.WriteString("No inline images.\n\n")
		return
	}
	for index, match := range matches {
		start := max(0, match[0]-80)
		end := min(len(html), match[1]+80)
		context := goldenImageDataURI.ReplaceAllString(html[start:end], "[image payload]")
		fmt.Fprintf(report, "- image %d: %sx%s; context %s\n", index+1, html[match[2]:match[3]], html[match[4]:match[5]], strconv.Quote(context))
	}
	report.WriteByte('\n')
}

func equalGoldenImageMetrics(left, right string) bool {
	leftMatches := goldenImageMarkup.FindAllStringSubmatch(left, -1)
	rightMatches := goldenImageMarkup.FindAllStringSubmatch(right, -1)
	if len(leftMatches) != len(rightMatches) {
		return false
	}
	for index := range leftMatches {
		if leftMatches[index][1] != rightMatches[index][1] || leftMatches[index][2] != rightMatches[index][2] {
			return false
		}
	}
	return true
}

func collectPDFGoldenInputs(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "golden" || entry.Name() == "pdf-stroke-bold-join" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".pdf") {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			paths = append(paths, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk PDF fixture directory: %v", err)
	}
	sort.Strings(paths)
	return paths
}

func fixturePaths(fixtures []goldenReportFixture) []string {
	paths := make([]string, len(fixtures))
	for index, fixture := range fixtures {
		paths[index] = fixture.Path
	}
	sort.Strings(paths)
	return paths
}

func readGoldenReportFile(t *testing.T, directory, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		t.Fatalf("read baseline golden %s: %v", filepath.Join(directory, name), err)
	}
	return string(content)
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func changedGoldenLines(left, right string) int {
	leftLines := strings.Split(left, "\n")
	rightLines := strings.Split(right, "\n")
	changed := 0
	maximum := len(leftLines)
	if len(rightLines) > maximum {
		maximum = len(rightLines)
	}
	for index := 0; index < maximum; index++ {
		if index >= len(leftLines) || index >= len(rightLines) || leftLines[index] != rightLines[index] {
			changed++
		}
	}
	return changed
}

func normalizeGoldenImageData(html string) string {
	return goldenImageDataURI.ReplaceAllString(html, "data:image/<payload>")
}

func goldenImagePayloadBytes(html string) int {
	const prefix = "base64,"
	total := 0
	for _, value := range goldenImageDataURI.FindAllString(html, -1) {
		if index := strings.Index(value, prefix); index >= 0 {
			total += len(value) - index - len(prefix)
		}
	}
	return total
}

func countSkladchikAdMarkers(text string) int {
	return strings.Count(text, "КУПЛЕНО НА") + strings.Count(strings.ToLower(text), "skladchik.org")
}

func renderGoldenDiffReport(entries []goldenReportEntry) string {
	var report strings.Builder
	report.WriteString("# Go PDF golden comparison\n\n")
	report.WriteString("Baseline: Rust `pdf-text-v59`. Go pipeline: `pdf-text-v63` with `pdfoxide`/`pdf_oxide` 0.3.83. Image payloads are normalized only for HTML structure comparison.\n\n")
	report.WriteString("| Fixture | Pages old → Go | Text changed lines | First page lines | Markdown lines | HTML changed | Images old → Go | Inline payload bytes old → Go | Encrypted | Ad markers old → Go | Categories |\n")
	report.WriteString("| --- | ---: | ---: | ---: | ---: | --- | ---: | ---: | --- | ---: | --- |\n")
	for _, entry := range entries {
		categories := strings.Join(entry.Categories, ", ")
		if categories == "" {
			categories = "none"
		}
		fmt.Fprintf(&report, "| `%s` | %d → %d | %d | %d | %d | %t | %d → %d | %d → %d | %t | %d → %d | %s |\n",
			entry.Fixture,
			entry.PageCountBaseline,
			entry.PageCountGo,
			entry.TextChangedLines,
			entry.FirstPageChangedLines,
			entry.MarkdownChangedLines,
			entry.HTMLStructureChanged,
			entry.ImageCountBaseline,
			entry.ImageCountGo,
			entry.InlineImageBytesOld,
			entry.InlineImageBytesGo,
			entry.EncryptedPDF,
			entry.AdMarkerCountBaseline,
			entry.AdMarkerCountGo,
			categories,
		)
	}
	return report.String()
}
