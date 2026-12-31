package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/export"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/overview"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/review_queue"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
	"github.com/kiberdruzhinnik/kpapers/internal/rss"
	"github.com/kiberdruzhinnik/kpapers/internal/services"
)

const policyFixedNow = "2026-12-25T12:34:56Z"

func seedPolicyCorpus(t *testing.T) *sql.DB {
	t.Helper()
	database := testdb.New(t)
	ctx := context.Background()
	for _, feed := range []struct{ id, name string }{{"feed-a", "Feed A"}, {"feed-archived", "Feed Z"}} {
		if _, err := feeds.Create(ctx, database, feed.id, feed.name, "", nil); err != nil {
			t.Fatalf("create feed %s: %v", feed.id, err)
		}
	}
	for _, year := range []struct {
		feed string
		year int64
	}{{"feed-a", 2026}, {"feed-a", 2025}, {"feed-a", 2024}, {"feed-archived", 2026}} {
		if changed, err := years.Create(ctx, database, year.feed, year.year); err != nil || !changed {
			t.Fatalf("create year %s/%d: changed=%t err=%v", year.feed, year.year, changed, err)
		}
	}
	for _, month := range []struct {
		id, feed string
		year, n  int64
	}{{"m1", "feed-a", 2026, 1}, {"m2", "feed-a", 2026, 2}, {"m3-arch", "feed-a", 2026, 3}, {"m4-inactive-year", "feed-a", 2024, 1}, {"m5-archived-feed", "feed-archived", 2026, 1}} {
		if changed, err := months.Create(ctx, database, month.id, month.feed, month.year, month.n, "yandex_disk", "https://disk.yandex.ru/d/fixture"); err != nil || !changed {
			t.Fatalf("create month %s: changed=%t err=%v", month.id, changed, err)
		}
	}
	for _, status := range []struct {
		name string
		set  func() (bool, error)
	}{{"inactive year", func() (bool, error) { return years.SetActive(ctx, database, "feed-a", 2024, false) }}, {"archived month", func() (bool, error) { return months.SetActive(ctx, database, "m3-arch", false) }}, {"archived feed", func() (bool, error) { return feeds.SetActive(ctx, database, "feed-archived", false) }}} {
		if changed, err := status.set(); err != nil || !changed {
			t.Fatalf("set %s: changed=%t err=%v", status.name, changed, err)
		}
	}

	for _, document := range []struct {
		id, month, filename, classification, status string
		override                                    *string
		cache                                       bool
	}{
		{id: "doc-ready", month: "m1", filename: "2026-01-01 Ready.pdf", classification: "publish", status: "success", cache: true},
		{id: "doc-promo", month: "m1", filename: "2026-01-02 Promotional.pdf", classification: "promotional", status: "success", cache: true},
		{id: "doc-include", month: "m1", filename: "2026-01-03 Included.pdf", classification: "promotional", status: "success", override: stringPointer("include"), cache: true},
		{id: "doc-exclude", month: "m1", filename: "2026-01-04 Excluded.pdf", classification: "publish", status: "success", override: stringPointer("exclude"), cache: true},
		{id: "doc-failed", month: "m1", filename: "2026-01-05 Failed.pdf", classification: "publish", status: "failure", cache: true},
		{id: "doc-pending", month: "m1", filename: "2026-01-06 Pending.pdf", classification: "publish", status: "pending"},
		{id: "doc-second", month: "m2", filename: "2026-02-01 Second.pdf", classification: "publish", status: "success", cache: true},
		{id: "doc-second-pending", month: "m2", filename: "2026-02-02 Second Pending.pdf", classification: "publish", status: "pending"},
		{id: "doc-arch-failure", month: "m3-arch", filename: "2026-03-01 Archived Failure.pdf", classification: "publish", status: "failure", cache: true},
		{id: "doc-arch-ready", month: "m3-arch", filename: "2026-03-02 Archived Ready.pdf", classification: "publish", status: "success", cache: true},
		{id: "doc-inactive-year", month: "m4-inactive-year", filename: "2024-01-01 Inactive Year.pdf", classification: "publish", status: "success", cache: true},
		{id: "doc-archived-feed-failure", month: "m5-archived-feed", filename: "2026-01-01 Archived Feed Failure.pdf", classification: "publish", status: "failure", cache: true},
		{id: "doc-archived-feed-ready", month: "m5-archived-feed", filename: "2026-01-02 Archived Feed Ready.pdf", classification: "publish", status: "success", cache: true},
	} {
		testdb.Document(t, database, document.id, document.month, "/"+document.id+".pdf", document.filename, document.classification, document.status, document.override)
		setPublicationDateFromFilename(t, database, document.id, document.filename)
		if document.cache {
			testdb.Cache(t, database, document.id, "Text for "+document.id, "<h1>"+document.id+"</h1><p>Body for "+document.id+"</p>")
		}
	}
	return database
}

func policyRSSItemIDs(t *testing.T, database *sql.DB, feedID string) []string {
	t.Helper()
	now, err := time.Parse(time.RFC3339, policyFixedNow)
	if err != nil {
		t.Fatal(err)
	}
	xml, err := rss.RenderAt(context.Background(), database, feedID, outputGoldenBaseURL, now, outputGoldenFormatter{})
	if err != nil {
		t.Fatalf("render RSS for %s: %v", feedID, err)
	}
	ids := make([]string, 0)
	for _, item := range strings.Split(xml, "<item>")[1:] {
		const startTag = "<guid isPermaLink=\"false\">"
		start := strings.Index(item, startTag)
		if start < 0 {
			t.Fatalf("RSS item has no guid: %q", item)
		}
		start += len(startTag)
		end := strings.Index(item[start:], "</guid>")
		if end < 0 {
			t.Fatalf("RSS item has no closing guid: %q", item)
		}
		ids = append(ids, item[start:start+end])
	}
	return ids
}

func policyExportNames(database *sql.DB, scope export.Scope) ([]string, error) {
	_, content, err := export.Assemble(context.Background(), database, scope, outputGoldenFormatter{})
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(archive.File))
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	return names, nil
}

func policyOverviewCounts(t *testing.T, database *sql.DB) [2]int64 {
	t.Helper()
	summary, err := overview.GetSummary(context.Background(), database)
	if err != nil {
		t.Fatalf("get overview: %v", err)
	}
	return [2]int64{summary.SourceFolderCount, summary.NeedsReviewCount}
}

func policyReviewQueueIDs(t *testing.T, database *sql.DB, archived bool) []string {
	t.Helper()
	documents, err := review_queue.List(context.Background(), database, archived)
	if err != nil {
		t.Fatalf("list review queue (archived=%t): %v", archived, err)
	}
	ids := make([]string, len(documents))
	for index := range documents {
		ids[index] = documents[index].ID
	}
	return ids
}

func policyDocumentIDs(t *testing.T, database *sql.DB, monthID string) []string {
	t.Helper()
	items, err := documents.ListByMonth(context.Background(), database, monthID)
	if err != nil {
		t.Fatalf("list documents for %s: %v", monthID, err)
	}
	ids := make([]string, len(items))
	for index := range items {
		ids[index] = items[index].ID
	}
	return ids
}

func policyAssertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("values = %#v, want %#v", got, want)
	}
}

func policyAssertBaseline(t *testing.T, database *sql.DB) {
	t.Helper()
	policyAssertStrings(t, policyRSSItemIDs(t, database, "feed-a"), []string{"doc-second", "doc-failed", "doc-include", "doc-ready"})
	if _, err := rss.RenderAt(context.Background(), database, "feed-archived", outputGoldenBaseURL, mustPolicyNow(t), outputGoldenFormatter{}); !errors.Is(err, rss.ErrNotFound) {
		t.Fatalf("archived feed RSS error = %v, want not found", err)
	}
	feedNames, err := policyExportNames(database, export.FeedScope("feed-a"))
	if err != nil {
		t.Fatalf("export feed: %v", err)
	}
	policyAssertStrings(t, feedNames, []string{
		"Feed-A/2026/01/2026-01-01-Ready.md",
		"Feed-A/2026/01/2026-01-03-Included.md",
		"Feed-A/2026/02/2026-02-01-Second.md",
	})
	if got := policyOverviewCounts(t, database); got != [2]int64{2, 3} {
		t.Fatalf("overview counts = %v, want [2 3]", got)
	}
	policyAssertStrings(t, policyReviewQueueIDs(t, database, false), []string{"doc-failed", "doc-pending", "doc-second-pending"})
	policyAssertStrings(t, policyReviewQueueIDs(t, database, true), []string{"doc-arch-failure", "doc-archived-feed-failure"})
	policyAssertStrings(t, policyDocumentIDs(t, database, "m1"), []string{"doc-ready", "doc-promo", "doc-include", "doc-exclude", "doc-failed", "doc-pending"})
}

func mustPolicyNow(t *testing.T) time.Time {
	t.Helper()
	now, err := time.Parse(time.RFC3339, policyFixedNow)
	if err != nil {
		t.Fatal(err)
	}
	return now
}

func TestPolicyPromotionOverridesKeepReviewQueueStable(t *testing.T) {
	database := seedPolicyCorpus(t)
	policyAssertBaseline(t, database)
	ctx := context.Background()

	include := "include"
	if err := services.SetPromotionOverride(ctx, database, "doc-promo", &include); err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, policyRSSItemIDs(t, database, "feed-a"), []string{"doc-second", "doc-failed", "doc-include", "doc-promo", "doc-ready"})
	names, err := policyExportNames(database, export.FeedScope("feed-a"))
	if err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, names, []string{"Feed-A/2026/01/2026-01-01-Ready.md", "Feed-A/2026/01/2026-01-02-Promotional.md", "Feed-A/2026/01/2026-01-03-Included.md", "Feed-A/2026/02/2026-02-01-Second.md"})
	policyAssertStrings(t, policyReviewQueueIDs(t, database, false), []string{"doc-failed", "doc-pending", "doc-second-pending"})
	listed, err := documents.ListByMonth(ctx, database, "m1")
	if err != nil {
		t.Fatal(err)
	}
	var promo *documents.SourceDocument
	for index := range listed {
		if listed[index].ID == "doc-promo" {
			promo = &listed[index]
		}
	}
	if promo == nil || promo.PromotionalOverride == nil || *promo.PromotionalOverride != "include" {
		t.Fatalf("promotion document override = %#v, want include", promo)
	}
	if err := services.SetPromotionOverride(ctx, database, "doc-promo", nil); err != nil {
		t.Fatal(err)
	}

	exclude := "exclude"
	if err := services.SetPromotionOverride(ctx, database, "doc-ready", &exclude); err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, policyRSSItemIDs(t, database, "feed-a"), []string{"doc-second", "doc-failed", "doc-include"})
	names, err = policyExportNames(database, export.FeedScope("feed-a"))
	if err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, names, []string{"Feed-A/2026/01/2026-01-03-Included.md", "Feed-A/2026/02/2026-02-01-Second.md"})
	policyAssertStrings(t, policyReviewQueueIDs(t, database, false), []string{"doc-failed", "doc-pending", "doc-second-pending"})
	if err := services.SetPromotionOverride(ctx, database, "doc-ready", nil); err != nil {
		t.Fatal(err)
	}
	if err := services.SetPromotionOverride(ctx, database, "doc-include", nil); err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, policyRSSItemIDs(t, database, "feed-a"), []string{"doc-second", "doc-failed", "doc-ready"})
	if err := services.SetPromotionOverride(ctx, database, "doc-include", &include); err != nil {
		t.Fatal(err)
	}

	invalid := "automatic"
	if err := services.SetPromotionOverride(ctx, database, "doc-ready", &invalid); !errors.Is(err, services.ErrInvalidInput) {
		t.Fatalf("invalid override error = %v, want invalid input", err)
	}
	if err := services.SetPromotionOverride(ctx, database, "missing-doc", nil); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("missing override target error = %v, want not found", err)
	}
	if err := services.SetPromotionOverride(ctx, database, "missing-doc", &invalid); !errors.Is(err, services.ErrInvalidInput) {
		t.Fatalf("invalid override for missing document error = %v, want invalid input", err)
	}
	policyAssertBaseline(t, database)
}

func TestPolicyArchiveRestoreRoutesDocumentsBetweenPublicAndReviewScopes(t *testing.T) {
	database := seedPolicyCorpus(t)
	policyAssertBaseline(t, database)
	ctx := context.Background()

	if changed, err := months.SetActive(ctx, database, "m2", false); err != nil || !changed {
		t.Fatalf("archive month: changed=%t err=%v", changed, err)
	}
	policyAssertStrings(t, policyRSSItemIDs(t, database, "feed-a"), []string{"doc-failed", "doc-include", "doc-ready"})
	names, err := policyExportNames(database, export.FeedScope("feed-a"))
	if err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, names, []string{"Feed-A/2026/01/2026-01-01-Ready.md", "Feed-A/2026/01/2026-01-03-Included.md"})
	if got := policyOverviewCounts(t, database); got != [2]int64{1, 2} {
		t.Fatalf("overview after month archive = %v, want [1 2]", got)
	}
	policyAssertStrings(t, policyReviewQueueIDs(t, database, false), []string{"doc-failed", "doc-pending"})
	policyAssertStrings(t, policyReviewQueueIDs(t, database, true), []string{"doc-second-pending", "doc-arch-failure", "doc-archived-feed-failure"})
	policyAssertStrings(t, policyDocumentIDs(t, database, "m2"), []string{"doc-second", "doc-second-pending"})
	if changed, err := months.SetActive(ctx, database, "m2", true); err != nil || !changed {
		t.Fatalf("restore month: changed=%t err=%v", changed, err)
	}
	policyAssertBaseline(t, database)

	if changed, err := feeds.SetActive(ctx, database, "feed-a", false); err != nil || !changed {
		t.Fatalf("archive feed: changed=%t err=%v", changed, err)
	}
	if _, err := rss.RenderAt(ctx, database, "feed-a", outputGoldenBaseURL, mustPolicyNow(t), outputGoldenFormatter{}); !errors.Is(err, rss.ErrNotFound) {
		t.Fatalf("archived feed RSS error = %v, want not found", err)
	}
	for _, scope := range []export.Scope{export.FeedScope("feed-a"), export.YearScope("feed-a", 2026), export.MonthScope("m1")} {
		if _, err := policyExportNames(database, scope); !errors.Is(err, export.ErrNotFound) {
			t.Errorf("archived feed export scope %#v error = %v, want not found", scope, err)
		}
	}
	if got := policyOverviewCounts(t, database); got != [2]int64{0, 0} {
		t.Fatalf("overview after feed archive = %v, want [0 0]", got)
	}
	policyAssertStrings(t, policyReviewQueueIDs(t, database, false), []string{})
	policyAssertStrings(t, policyReviewQueueIDs(t, database, true), []string{"doc-failed", "doc-pending", "doc-second-pending", "doc-arch-failure", "doc-archived-feed-failure"})
	if changed, err := feeds.SetActive(ctx, database, "feed-a", true); err != nil || !changed {
		t.Fatalf("restore feed: changed=%t err=%v", changed, err)
	}
	policyAssertBaseline(t, database)

	if changed, err := years.SetActive(ctx, database, "feed-a", 2026, false); err != nil || !changed {
		t.Fatalf("archive year: changed=%t err=%v", changed, err)
	}
	policyAssertStrings(t, policyRSSItemIDs(t, database, "feed-a"), []string{})
	if names, err := policyExportNames(database, export.FeedScope("feed-a")); err != nil || len(names) != 0 {
		t.Fatalf("feed export with archived year = %v, %v; want empty", names, err)
	}
	for _, scope := range []export.Scope{export.YearScope("feed-a", 2026), export.MonthScope("m1")} {
		if _, err := policyExportNames(database, scope); !errors.Is(err, export.ErrNotFound) {
			t.Errorf("archived year export scope %#v error = %v, want not found", scope, err)
		}
	}
	if got := policyOverviewCounts(t, database); got != [2]int64{0, 0} {
		t.Fatalf("overview after year archive = %v, want [0 0]", got)
	}
	policyAssertStrings(t, policyReviewQueueIDs(t, database, false), []string{})
	policyAssertStrings(t, policyReviewQueueIDs(t, database, true), []string{"doc-failed", "doc-pending", "doc-second-pending", "doc-arch-failure", "doc-archived-feed-failure"})
	if changed, err := years.SetActive(ctx, database, "feed-a", 2026, true); err != nil || !changed {
		t.Fatalf("restore year: changed=%t err=%v", changed, err)
	}
	policyAssertBaseline(t, database)

	if changed, err := feeds.SetActive(ctx, database, "missing", false); err != nil || changed {
		t.Fatalf("archive missing feed: changed=%t err=%v, want false without error", changed, err)
	}
	if changed, err := months.SetActive(ctx, database, "missing", false); err != nil || changed {
		t.Fatalf("archive missing month: changed=%t err=%v, want false without error", changed, err)
	}
	if changed, err := years.SetActive(ctx, database, "feed-a", 1999, false); err != nil || changed {
		t.Fatalf("archive missing year: changed=%t err=%v, want false without error", changed, err)
	}
}

func TestPolicyExportScopesAndDocumentListsFollowStoredState(t *testing.T) {
	database := seedPolicyCorpus(t)

	names, err := policyExportNames(database, export.YearScope("feed-a", 2026))
	if err != nil {
		t.Fatal(err)
	}
	policyAssertStrings(t, names, []string{"Feed-A/2026/01/2026-01-01-Ready.md", "Feed-A/2026/01/2026-01-03-Included.md", "Feed-A/2026/02/2026-02-01-Second.md"})
	if names, err := policyExportNames(database, export.YearScope("feed-a", 2025)); err != nil || len(names) != 0 {
		t.Fatalf("empty year export = %v, %v; want empty", names, err)
	}
	for _, scope := range []export.Scope{export.YearScope("feed-a", 2024), export.YearScope("feed-a", 1999), export.YearScope("feed-archived", 2026)} {
		if _, err := policyExportNames(database, scope); !errors.Is(err, export.ErrNotFound) {
			t.Errorf("year export scope %#v error = %v, want not found", scope, err)
		}
	}

	for _, test := range []struct {
		id   string
		want []string
	}{{"m1", []string{"Feed-A/2026/01/2026-01-01-Ready.md", "Feed-A/2026/01/2026-01-03-Included.md"}}, {"m2", []string{"Feed-A/2026/02/2026-02-01-Second.md"}}} {
		got, err := policyExportNames(database, export.MonthScope(test.id))
		if err != nil {
			t.Fatalf("export month %s: %v", test.id, err)
		}
		policyAssertStrings(t, got, test.want)
	}
	for _, id := range []string{"m3-arch", "m4-inactive-year", "m5-archived-feed", "missing"} {
		if _, err := policyExportNames(database, export.MonthScope(id)); !errors.Is(err, export.ErrNotFound) {
			t.Errorf("month export %s error = %v, want not found", id, err)
		}
	}

	policyAssertStrings(t, policyDocumentIDs(t, database, "m3-arch"), []string{"doc-arch-failure", "doc-arch-ready"})
	if got := policyDocumentIDs(t, database, "m5-archived-feed"); len(got) != 2 {
		t.Fatalf("archived feed document count = %d, want 2", len(got))
	}
	policyAssertStrings(t, policyDocumentIDs(t, database, "missing"), []string{})
	listed, err := documents.ListByMonth(context.Background(), database, "m1")
	if err != nil {
		t.Fatal(err)
	}
	gotOverrides := make([]string, 0, len(listed))
	for _, item := range listed {
		value := ""
		if item.PromotionalOverride != nil {
			value = *item.PromotionalOverride
		}
		gotOverrides = append(gotOverrides, item.ID+":"+value)
	}
	policyAssertStrings(t, gotOverrides, []string{"doc-ready:", "doc-promo:", "doc-include:include", "doc-exclude:exclude", "doc-failed:", "doc-pending:"})
}
