package services

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/db"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/cached_content"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/forum_searches"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/jobs"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

type testPDFProcessor struct {
	result ProcessedPDF
	err    error
	calls  int
}

func (processor *testPDFProcessor) CacheFingerprint(source string) string { return "pdf-v60:" + source }

func (processor *testPDFProcessor) ProcessPDF(_ string, _ []byte, _ uint64, _ PDFOutput) (ProcessedPDF, error) {
	processor.calls++
	return processor.result, processor.err
}

func TestScheduleDueAtQueuesOnlyCurrentMonthAndDeduplicates(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Feed", "current", 2026, 11)
	if inserted, err := months.Create(context.Background(), database, "previous", "feed", 2026, 10, "yandex_disk", "https://example.test/prev"); err != nil || !inserted {
		t.Fatalf("insert previous month: inserted=%t err=%v", inserted, err)
	}
	now := time.Date(2026, time.November, 15, 12, 0, 0, 0, time.UTC)
	if err := months.SetNextRefresh(context.Background(), database, "previous", db.FormatTimestamp(now)); err != nil {
		t.Fatal(err)
	}
	if err := ScheduleDueAt(context.Background(), database, now, 3600); err != nil {
		t.Fatal(err)
	}
	queued, err := jobs.NextQueued(context.Background(), database)
	if err != nil || queued == nil || queued.MonthID == nil || *queued.MonthID != "current" {
		t.Fatalf("queued month = %#v, err=%v", queued, err)
	}
	previous, err := months.Get(context.Background(), database, "previous")
	if err != nil || previous.NextRefreshAt != nil {
		t.Fatalf("previous next refresh = %#v, err=%v", previous, err)
	}
	if err := ScheduleDueAt(context.Background(), database, now, 3600); err != nil {
		t.Fatal(err)
	}
	count, err := database.QueryContext(context.Background(), "SELECT COUNT(*) FROM refresh_jobs WHERE status IN ('queued','running') AND month_id='current'")
	if err != nil {
		t.Fatal(err)
	}
	defer count.Close()
	if !count.Next() {
		t.Fatal("missing pending job count")
	}
	var pending int
	if err := count.Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("pending count = %d, err=%v", pending, err)
	}
}

func TestDiscoverMonthAndExtractUseFixtureProvider(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 11)
	root := t.TempDir()
	folder := filepath.Join(root, "demo")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "article.pdf"), []byte("%PDF-fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("E2E_FIXTURE_MODE", "true")
	t.Setenv("E2E_FIXTURE_DIR", root)
	if _, err := database.ExecContext(context.Background(), "UPDATE feed_months SET source_url='fixture://demo/' WHERE id='month'"); err != nil {
		t.Fatal(err)
	}
	runtime := config.AppConfig{MaxPDFBytes: 1024, E2EFixtureMode: true, E2EFixtureDir: &root}
	if got, err := DiscoverMonth(context.Background(), database, "month", runtime); err != nil || got.DiscoveredPDFs != 1 {
		t.Fatalf("discovery = %#v, err=%v", got, err)
	}
	processor := &testPDFProcessor{result: ProcessedPDF{FullText: "published text", FirstPage: "first page", HTML: "<p>published</p>", PageCount: 2, Classification: "publish"}}
	result, err := ExtractDocument(context.Background(), database, "", false, runtime, processor)
	if !errors.Is(err, ErrNotFound) || result.Status != "" {
		t.Fatalf("missing document = %#v, err=%v", result, err)
	}
	rows, err := database.QueryContext(context.Background(), "SELECT id FROM source_documents WHERE month_id='month'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("discovery did not insert a document")
	}
	var documentID string
	if err := rows.Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	result, err = ExtractDocument(context.Background(), database, documentID, false, runtime, processor)
	if err != nil || result.Status != "success" || result.PageCount != 2 || result.Characters != len("published text") || processor.calls != 1 {
		t.Fatalf("extraction = %#v, calls=%d, err=%v", result, processor.calls, err)
	}
	stored, err := cached_content.GetMetadata(context.Background(), database, documentID)
	if err != nil || stored == nil || stored.FirstPageText != "first page" || stored.PageCount != 2 {
		t.Fatalf("stored cache = %#v, err=%v", stored, err)
	}
	if err := documents.MarkFailure(context.Background(), database, documentID, "previous failure"); err != nil {
		t.Fatal(err)
	}
	result, err = ExtractDocument(context.Background(), database, documentID, false, runtime, processor)
	if err != nil || result.Status != "cached" || processor.calls != 1 {
		t.Fatalf("cached result = %#v, calls=%d, err=%v", result, processor.calls, err)
	}
	lastError, err := documents.LastError(context.Background(), database, documentID)
	if err != nil || lastError != nil {
		t.Fatalf("restored document error = %v, err=%v", lastError, err)
	}
}

func TestExtractionFailureKeepsLastSuccessfulCacheAndCapsError(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 11)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty", "missing.pdf"), []byte("%PDF-fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("E2E_FIXTURE_MODE", "true")
	t.Setenv("E2E_FIXTURE_DIR", root)
	if _, err := database.ExecContext(context.Background(), "UPDATE feed_months SET source_url='fixture://empty/' WHERE id='month'"); err != nil {
		t.Fatal(err)
	}
	testdb.Document(t, database, "doc", "month", "missing.pdf", "missing.pdf", "publish", "success", nil)
	testdb.Cache(t, database, "doc", "last successful text", "<p>last success</p>")
	runtime := config.AppConfig{MaxPDFBytes: 1024, E2EFixtureMode: true, E2EFixtureDir: &root}
	longError := strings.Repeat("details ", 80)
	processor := &testPDFProcessor{err: errors.New(longError)}
	result, err := ExtractDocument(context.Background(), database, "doc", true, runtime, processor)
	if !errors.Is(err, ErrUpstream) || result.Status != "" {
		t.Fatalf("failure result = %#v, err=%v", result, err)
	}
	metadata, err := cached_content.GetMetadata(context.Background(), database, "doc")
	if err != nil || metadata == nil || metadata.FirstPageText != "last successful text" {
		t.Fatalf("last successful cache = %#v, err=%v", metadata, err)
	}
	lastError, err := documents.LastError(context.Background(), database, "doc")
	if err != nil || lastError == nil || len([]rune(*lastError)) > 500 {
		t.Fatalf("failure detail length = %v, err=%v", lastError, err)
	}
}

func TestDiscoveryClaimUsesGlobalIntervalAndEmptyWorkspaceDoesNotClaim(t *testing.T) {
	database := testdb.New(t)
	now := time.Date(2026, time.November, 15, 12, 0, 0, 0, time.UTC)
	if due, err := ClaimDueDiscovery(context.Background(), database, now, 3600); err != nil || len(due) != 0 {
		t.Fatalf("empty claim = %v, err=%v", due, err)
	}
	var lastAttempt sql.NullString
	if err := database.QueryRowContext(context.Background(), "SELECT value FROM application_settings WHERE key=?", lastDiscoverySetting).Scan(&lastAttempt); err != sql.ErrNoRows {
		t.Fatalf("empty workspace wrote marker: value=%v err=%v", lastAttempt, err)
	}
	if _, err := database.ExecContext(context.Background(), "INSERT INTO feeds (id,slug,display_name) VALUES ('feed','feed','Feed')"); err != nil {
		t.Fatal(err)
	}
	if err := forum_searches.Create(context.Background(), database, "search", "feed", "coffee", 2026); err != nil {
		t.Fatal(err)
	}
	due, err := ClaimDueDiscovery(context.Background(), database, now, 3600)
	if err != nil || len(due) != 1 || due[0] != "search" {
		t.Fatalf("first claim = %v, err=%v", due, err)
	}
	due, err = ClaimDueDiscovery(context.Background(), database, now.Add(30*time.Minute), 3600)
	if err != nil || len(due) != 0 {
		t.Fatalf("early claim = %v, err=%v", due, err)
	}
}

func TestForumDiscoveryGuardAndErrorTruncation(t *testing.T) {
	if !acquireSearch("search-test") {
		t.Fatal("first search guard was rejected")
	}
	if acquireSearch("search-test") {
		t.Fatal("parallel search guard was accepted")
	}
	releaseSearch("search-test")
	if !acquireSearch("search-test") {
		t.Fatal("released search guard stayed locked")
	}
	releaseSearch("search-test")
	if got := truncateDiscoveryError(strings.Repeat("x", 501)); len([]rune(got)) != 500 || !strings.HasSuffix(got, "...") {
		t.Fatalf("truncated error length=%d suffix=%q", len([]rune(got)), got[len(got)-3:])
	}
}

func TestSchedulerStopsAfterContextCancellation(t *testing.T) {
	database := testdb.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	RunScheduler(ctx, RefreshService{Database: database, Runtime: config.AppConfig{CurrentMonthRefreshSeconds: 3600}})
}
