package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/export"
	"github.com/kiberdruzhinnik/kpapers/internal/pdf"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
	"github.com/kiberdruzhinnik/kpapers/internal/rss"
	"github.com/kiberdruzhinnik/kpapers/tests/support"
)

const (
	outputGoldenBaseURL = "https://kpapers.example/"
	outputGoldenNow     = "2026-12-25T12:34:56Z"
)

type outputGoldenFormatter struct{}

func (outputGoldenFormatter) FilenameDisplayTitle(filename string) string {
	return pdf.FilenameDisplayTitle(filename)
}

func (outputGoldenFormatter) NormalizeArticleHeadingHTML(html, filename string) string {
	return pdf.NormalizeArticleHeadingHTML(html, filename)
}

func (outputGoldenFormatter) HTMLToMarkdown(html string) string { return pdf.HTMLToMarkdown(html) }

func TestRSSAndExportGoldensMatchFixedCorpus(t *testing.T) {
	database := testdb.New(t)
	seedOutputGoldenCorpus(t, database)
	now, err := time.Parse(time.RFC3339, outputGoldenNow)
	if err != nil {
		t.Fatal(err)
	}

	rssXML, err := rss.RenderAt(context.Background(), database, "feed-alpha", outputGoldenBaseURL, now, outputGoldenFormatter{})
	if err != nil {
		t.Fatalf("render RSS: %v", err)
	}
	if err := support.AssertGolden("output/rss/feed-alpha.xml", []byte(rssXML)); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name  string
		scope export.Scope
	}{
		{name: "feed-alpha.zip", scope: export.FeedScope("feed-alpha")},
		{name: "feed-alpha-2026.zip", scope: export.YearScope("feed-alpha", 2026)},
		{name: "feed-alpha-2026-12.zip", scope: export.MonthScope("m-2026-12")},
	} {
		_, archive, err := export.Assemble(context.Background(), database, test.scope, outputGoldenFormatter{})
		if err != nil {
			t.Fatalf("export %s: %v", test.name, err)
		}
		if err := support.AssertGolden("output/export/"+test.name, archive); err != nil {
			t.Fatalf("export golden %s: %v\n%s", test.name, err, outputZipGoldenDifference("output/export/"+test.name, archive))
		}
		if test.name == "feed-alpha-2026-12.zip" {
			_, repeated, err := export.Assemble(context.Background(), database, test.scope, outputGoldenFormatter{})
			if err != nil || string(repeated) != string(archive) {
				t.Fatalf("repeated month export differs: err=%v", err)
			}
		}
	}
}

func outputZipGoldenDifference(name string, actual []byte) string {
	expected, err := os.ReadFile(support.GoldenPath(name))
	if err != nil {
		return fmt.Sprintf("read expected ZIP: %v", err)
	}
	expectedEntries, expectedNames, err := outputZipEntries(expected)
	if err != nil {
		return fmt.Sprintf("read expected ZIP entries: %v", err)
	}
	actualEntries, actualNames, err := outputZipEntries(actual)
	if err != nil {
		return fmt.Sprintf("read actual ZIP entries: %v", err)
	}
	if strings.Join(expectedNames, "\n") != strings.Join(actualNames, "\n") {
		return fmt.Sprintf("ZIP entry names differ\nexpected: %q\nactual: %q", expectedNames, actualNames)
	}
	var report strings.Builder
	for _, entryName := range expectedNames {
		if bytes.Equal(expectedEntries[entryName], actualEntries[entryName]) {
			continue
		}
		fmt.Fprintf(&report, "entry %s:\n%s\n", entryName, support.DiffReport(expectedEntries[entryName], actualEntries[entryName]))
	}
	if report.Len() == 0 {
		return "ZIP entry names and contents match; only the raw compressed archive bytes differ."
	}
	return strings.TrimRight(report.String(), "\n")
}

func outputZipEntries(content []byte) (map[string][]byte, []string, error) {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, nil, err
	}
	entries := make(map[string][]byte, len(archive.File))
	names := make([]string, 0, len(archive.File))
	for _, file := range archive.File {
		reader, err := file.Open()
		if err != nil {
			return nil, nil, err
		}
		entry, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			return nil, nil, readErr
		}
		if closeErr != nil {
			return nil, nil, closeErr
		}
		entries[file.Name] = entry
		names = append(names, file.Name)
	}
	return entries, names, nil
}

func seedOutputGoldenCorpus(t *testing.T, database *sql.DB) {
	t.Helper()
	ctx := context.Background()
	if _, err := feeds.Create(ctx, database, "feed-alpha", "Alpha Analyst", "Alpha & <Friends>", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := feeds.Create(ctx, database, "feed-beta", "Beta Archive", "Inactive feed", nil); err != nil {
		t.Fatal(err)
	}
	for _, value := range []struct {
		feed string
		year int64
	}{{"feed-alpha", 2026}, {"feed-alpha", 2025}, {"feed-alpha", 2024}, {"feed-beta", 2026}} {
		if changed, err := years.Create(ctx, database, value.feed, value.year); err != nil || !changed {
			t.Fatalf("create year %s/%d: changed=%t err=%v", value.feed, value.year, changed, err)
		}
	}
	for _, value := range []struct {
		id   string
		feed string
		year int64
		mon  int64
	}{{"m-2026-12", "feed-alpha", 2026, 12}, {"m-2026-11", "feed-alpha", 2026, 11}, {"m-2026-09", "feed-alpha", 2026, 9}, {"m-2025-12", "feed-alpha", 2025, 12}, {"m-2024-12", "feed-alpha", 2024, 12}, {"m-beta-2026-12", "feed-beta", 2026, 12}} {
		if changed, err := months.Create(ctx, database, value.id, value.feed, value.year, value.mon, "yandex_disk", "https://disk.yandex.ru/d/fixture"); err != nil || !changed {
			t.Fatalf("create month %s: changed=%t err=%v", value.id, changed, err)
		}
	}
	if changed, err := years.SetActive(ctx, database, "feed-alpha", 2024, false); err != nil || !changed {
		t.Fatalf("deactivate 2024: changed=%t err=%v", changed, err)
	}
	if changed, err := months.SetActive(ctx, database, "m-2026-09", false); err != nil || !changed {
		t.Fatalf("deactivate 2026-09: changed=%t err=%v", changed, err)
	}
	if changed, err := feeds.SetActive(ctx, database, "feed-beta", false); err != nil || !changed {
		t.Fatalf("deactivate beta feed: changed=%t err=%v", changed, err)
	}

	for _, value := range []struct {
		id, month, path, filename, classification, status string
		override                                          *string
		text, html                                        string
	}{
		{id: "doc-publish", month: "m-2026-12", path: "publish.pdf", filename: "2026-12-01 Article One.pdf", classification: "publish", status: "success", text: "First Heading\nBody one.", html: "<h1>First Heading</h1>\n<p>Body one.</p>"},
		{id: "doc-promotional", month: "m-2026-12", path: "promotional.pdf", filename: "2026-12-02 Promotional Default.pdf", classification: "promotional", status: "success", text: "Promo\nHidden.", html: "<h1>Promo</h1>\n<p>Hidden.</p>"},
		{id: "doc-include", month: "m-2026-12", path: "include.pdf", filename: "2026-12-03 Promo Override Include.pdf", classification: "promotional", status: "success", override: stringPointer("include"), text: "Included\nOverride body.", html: "<h2>Included</h2>\n<p>Override body.</p>"},
		{id: "doc-exclude", month: "m-2026-12", path: "exclude.pdf", filename: "2026-12-04 Publish Override Exclude.pdf", classification: "publish", status: "success", override: stringPointer("exclude"), text: "Excluded\nOverride body.", html: "<h1>Excluded</h1>\n<p>Override body.</p>"},
		{id: "doc-failure", month: "m-2026-12", path: "failure.pdf", filename: "2026-12-05 Failed Extraction Cached.pdf", classification: "publish", status: "failure", text: "Cached Heading\nStill served in RSS.", html: "<h1>Cached Heading</h1>\n<p>Still served in RSS.</p>"},
		{id: "doc-pending", month: "m-2026-12", path: "pending.pdf", filename: "2026-12-06 Pending Without Cache.pdf", classification: "publish", status: "pending"},
		{id: "doc-no-html", month: "m-2026-11", path: "no-html.pdf", filename: "2026-11-10 Plain Text Only.pdf", classification: "publish", status: "success", text: "Plain text\nOnly body."},
		{id: "doc-duplicate-a", month: "m-2026-11", path: "dup-a.pdf", filename: "2026-11-11 Duplicate Name.pdf", classification: "publish", status: "success", text: "Duplicate A\nBody A.", html: "<h1>Duplicate A</h1>\n<p>Body A.</p>"},
		{id: "doc-duplicate-b", month: "m-2026-11", path: "dup-b.pdf", filename: "2026-11-11 Duplicate Name.pdf", classification: "publish", status: "success", text: "Duplicate B\nBody B.", html: "<h1>Duplicate B</h1>\n<p>Body B.</p>"},
		{id: "doc-2025", month: "m-2025-12", path: "old.pdf", filename: "2025-12-31 Previous Year.pdf", classification: "publish", status: "success", text: "Previous Year\nOld body.", html: "<h1>Previous Year</h1>\n<p>Old body.</p>"},
		{id: "doc-archived-month", month: "m-2026-09", path: "archived-month.pdf", filename: "2026-09-15 Archived Month.pdf", classification: "publish", status: "success", text: "Archived Month\nHidden.", html: "<h1>Archived Month</h1>\n<p>Hidden.</p>"},
		{id: "doc-inactive-year", month: "m-2024-12", path: "inactive-year.pdf", filename: "2024-12-15 Inactive Year.pdf", classification: "publish", status: "success", text: "Inactive Year\nHidden.", html: "<h1>Inactive Year</h1>\n<p>Hidden.</p>"},
		{id: "doc-beta", month: "m-beta-2026-12", path: "beta.pdf", filename: "2026-12-20 Beta Document.pdf", classification: "publish", status: "success", text: "Beta\nHidden from alpha.", html: "<h1>Beta</h1>\n<p>Hidden from alpha.</p>"},
	} {
		testdb.Document(t, database, value.id, value.month, value.path, value.filename, value.classification, value.status, value.override)
		setPublicationDateFromFilename(t, database, value.id, value.filename)
		if value.status == "pending" {
			continue
		}
		testdb.Cache(t, database, value.id, value.text, value.html)
	}
}

func stringPointer(value string) *string { return &value }

func setPublicationDateFromFilename(t testing.TB, database *sql.DB, documentID, filename string) {
	t.Helper()
	if len(filename) < len("2006-01-02") {
		t.Fatalf("filename %q has no publication date prefix", filename)
	}
	date, err := time.Parse("2006-01-02", filename[:len("2006-01-02")])
	if err != nil {
		t.Fatalf("parse publication date from %q: %v", filename, err)
	}
	if _, err := database.ExecContext(context.Background(), "UPDATE source_documents SET publication_date=? WHERE id=?", date.Format("2006-01-02"), documentID); err != nil {
		t.Fatalf("set publication date for %s: %v", documentID, err)
	}
}
