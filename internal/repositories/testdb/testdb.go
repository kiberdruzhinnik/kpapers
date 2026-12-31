// Package testdb provides isolated, fully migrated databases to repository tests.
package testdb

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/db"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
)

func New(t testing.TB) *sql.DB {
	t.Helper()
	database, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "repositories.sqlite"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if err := db.Migrate(context.Background(), database); err != nil {
		_ = database.Close()
		t.Fatalf("migrate test database: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	return database
}

func Scope(t testing.TB, database *sql.DB, feedID, feedName, monthID string, year, month int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := feeds.Create(ctx, database, feedID, feedName, "", nil); err != nil {
		t.Fatalf("create feed: %v", err)
	}
	if ok, err := years.Create(ctx, database, feedID, year); err != nil || !ok {
		t.Fatalf("create year: changed=%t err=%v", ok, err)
	}
	if ok, err := months.Create(ctx, database, monthID, feedID, year, month, "yandex_disk", "https://example.test/source"); err != nil || !ok {
		t.Fatalf("create month: changed=%t err=%v", ok, err)
	}
}

func Document(t testing.TB, database *sql.DB, id, monthID, path, filename, classification, status string, override *string) {
	t.Helper()
	_, err := database.ExecContext(context.Background(),
		"INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, promotional_classification, promotional_override, extraction_status) VALUES (?, ?, ?, ?, 'https://example.test/doc.pdf', ?, 10, ?, ?, ?)",
		id, monthID, path, filename, id, classification, override, status,
	)
	if err != nil {
		t.Fatalf("insert document: %v", err)
	}
}

func Cache(t testing.TB, database *sql.DB, documentID, text, html string) {
	t.Helper()
	_, err := database.ExecContext(context.Background(),
		"INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES (?, ?, ?, ?, ?, 1)",
		documentID, documentID, text, text, html,
	)
	if err != nil {
		t.Fatalf("insert cached content: %v", err)
	}
}
