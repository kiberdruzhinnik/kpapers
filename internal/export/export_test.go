package export

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

type testFormatter struct{}

func (testFormatter) FilenameDisplayTitle(filename string) string        { return markdownTitle(filename) }
func (testFormatter) NormalizeArticleHeadingHTML(value, _ string) string { return value }
func (testFormatter) HTMLToMarkdown(value string) string                 { return value }

func TestAssembleWritesScopedSafeMarkdownZIP(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Ada Feed", "month", 2026, 11)
	testdb.Document(t, database, "one", "month", "/one.pdf", "entry.pdf", "publish", "success", nil)
	testdb.Cache(t, database, "one", "source text", "")
	testdb.Document(t, database, "two", "month", "/two.pdf", "entry.pdf", "publish", "success", nil)
	testdb.Cache(t, database, "two", "source text 2", "")

	name, archiveBytes, err := Assemble(context.Background(), database, MonthScope("month"), testFormatter{})
	if err != nil {
		t.Fatal(err)
	}
	if name != "Ada-Feed-2026-11.zip" {
		t.Fatalf("download name = %q", name)
	}
	archive, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) != 2 {
		t.Fatalf("ZIP entries = %d", len(archive.File))
	}
	if archive.File[0].Name != "Ada-Feed/2026/11/entry.md" || archive.File[1].Name != "Ada-Feed/2026/11/entry-2.md" {
		t.Fatalf("entry names = %q, %q", archive.File[0].Name, archive.File[1].Name)
	}
	if got := archive.File[0].Modified; !got.Equal(time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("entry timestamp = %s", got)
	}
	reader, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || string(body) != "## entry\n\nsource text\n" {
		t.Fatalf("entry body = %q, err=%v", body, err)
	}
}

func TestExportPathAndDownloadNameSanitization(t *testing.T) {
	if got := safeComponent("../Ada / Feed"); got != "_Ada-_-Feed" {
		t.Fatalf("safe component = %q", got)
	}
	if got := markdownTitle(`nested\A #1.pdf`); got != "A #1" {
		t.Fatalf("markdown title = %q", got)
	}
	if got := escapeMarkdownTitle(`a\b#[x]`); got != `a\\b\#\[x\]` {
		t.Fatalf("escaped title = %q", got)
	}
	if got := downloadName("Ada Feed", nil, nil); got != "Ada-Feed.zip" {
		t.Fatalf("feed download name = %q", got)
	}
	if got := downloadName("---", nil, nil); got != "kpapers.zip" {
		t.Fatalf("empty download name = %q", got)
	}
	if got := strings.TrimSpace(safeComponent("..")); got != "entry" {
		t.Fatalf("empty path component = %q", got)
	}
}

func TestAssembleReturnsAValidEmptyArchiveForEmptyScope(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Ada Feed", "empty-month", 2026, 3)
	name, archiveBytes, err := Assemble(context.Background(), database, MonthScope("empty-month"), testFormatter{})
	if err != nil {
		t.Fatal(err)
	}
	if name != "Ada-Feed-2026-03.zip" {
		t.Fatalf("empty export name = %q", name)
	}
	archive, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		t.Fatalf("empty ZIP is invalid: %v", err)
	}
	if len(archive.File) != 0 {
		t.Fatalf("empty export contains %d entries", len(archive.File))
	}
}
