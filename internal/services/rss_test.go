package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

func TestFixtureDownloadURLRequiresHTTPSAndFixtureHost(t *testing.T) {
	for _, value := range []struct {
		raw  string
		want string
	}{
		{"https://fixture.invalid/demo/article.pdf", "https://fixture.invalid/demo/article.pdf"},
		{"http://fixture.invalid/demo/article.pdf", ""},
		{"https://example.test/demo/article.pdf", ""},
		{"not a URL", ""},
	} {
		parsed, err := fixturePublicURL(value.raw)
		if value.want == "" {
			if !errors.Is(err, ErrUpstream) {
				t.Errorf("fixturePublicURL(%q) error = %v", value.raw, err)
			}
			continue
		}
		if err != nil || parsed.String() != value.want {
			t.Errorf("fixturePublicURL(%q) = %v, %v", value.raw, parsed, err)
		}
	}
}

func TestDownloadTargetRedirectsOnlyToValidatedFixtureURL(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "demo")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "article.pdf"), []byte("%PDF-fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("E2E_FIXTURE_MODE", "true")
	t.Setenv("E2E_FIXTURE_DIR", root)

	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 12)
	if _, err := database.ExecContext(context.Background(), "UPDATE feed_months SET source_url=? WHERE id=?", "fixture://demo/", "month"); err != nil {
		t.Fatal(err)
	}
	testdb.Document(t, database, "doc", "month", "article.pdf", "article.pdf", "publish", "success", nil)
	testdb.Cache(t, database, "doc", "source text", "<p>source text</p>")

	target, err := DownloadTarget(context.Background(), database, "doc", true, config.AppConfig{E2EFixtureMode: true, E2EFixtureDir: &root})
	if err != nil {
		t.Fatal(err)
	}
	if target.String() != "https://fixture.invalid/demo/article.pdf" {
		t.Fatalf("download redirect target = %q", target.String())
	}
}

func TestRenderRSSMapsMissingFeedToNotFound(t *testing.T) {
	database := testdb.New(t)
	_, err := RenderRSS(context.Background(), database, "missing", "https://kpapers.example", time.Unix(0, 0), passthroughRSSFormatter{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("RenderRSS() missing feed error = %v", err)
	}
}

type passthroughRSSFormatter struct{}

func (passthroughRSSFormatter) FilenameDisplayTitle(filename string) string { return filename }

func (passthroughRSSFormatter) NormalizeArticleHeadingHTML(value, _ string) string { return value }
