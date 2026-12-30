package repositories_test

import (
	"context"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories/cached_content"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/forum_searches"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/jobs"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/overview"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/publications"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/review_queue"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/settings"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
)

func TestFeedYearAndMonthQueriesPreserveScopeAndActivity(t *testing.T) {
	database := testdb.New(t)
	ctx := context.Background()
	if _, err := feeds.Create(ctx, database, "feed-b", "Beta", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := feeds.Create(ctx, database, "feed-a", "Alpha", "", nil); err != nil {
		t.Fatal(err)
	}
	listed, err := feeds.List(ctx, database)
	if err != nil || len(listed) != 2 || listed[0].ID != "feed-a" {
		t.Fatalf("feed order = %#v, err=%v", listed, err)
	}
	if active, err := feeds.ExistsActive(ctx, database, "feed-a"); err != nil || !active {
		t.Fatalf("active feed = %t, err=%v", active, err)
	}
	proxyURL := "socks5://proxy.example:1080"
	if changed, err := feeds.SetProxy(ctx, database, "feed-a", "custom", &proxyURL); err != nil || !changed {
		t.Fatalf("set proxy = %t, err=%v", changed, err)
	}
	proxy, err := feeds.GetProxyConfig(ctx, database, "feed-a")
	if err != nil || proxy == nil || proxy.Mode != "custom" || proxy.URL == nil || *proxy.URL != proxyURL {
		t.Fatalf("proxy config = %#v, err=%v", proxy, err)
	}
	if updated, err := feeds.Update(ctx, database, "feed-a", "Alpha 2", "updated", nil); err != nil || updated == nil || updated.DisplayName != "Alpha 2" {
		t.Fatalf("update feed = %#v, err=%v", updated, err)
	}
	if ok, err := years.Create(ctx, database, "feed-a", 2025); err != nil || !ok {
		t.Fatalf("create year 2025 = %t, err=%v", ok, err)
	}
	if ok, err := years.Create(ctx, database, "feed-a", 2026); err != nil || !ok {
		t.Fatalf("create year 2026 = %t, err=%v", ok, err)
	}
	if ok, err := years.Create(ctx, database, "missing", 2026); err != nil || ok {
		t.Fatalf("create missing-feed year = %t, err=%v", ok, err)
	}
	listedYears, err := years.List(ctx, database, "feed-a")
	if err != nil || len(listedYears) != 2 || listedYears[0].Year != 2026 {
		t.Fatalf("year order = %#v, err=%v", listedYears, err)
	}
	if !mustBool(t, years.ExistsActive(ctx, database, "feed-a", 2026)) {
		t.Fatal("active year was not found")
	}
	if _, err := years.ActiveExportInfo(ctx, database, "feed-a", 2026); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		id    string
		month int64
	}{{"dec", 12}, {"jan", 1}} {
		if ok, err := months.Create(ctx, database, entry.id, "feed-a", 2026, entry.month, "yandex_disk", "https://example.test/source"); err != nil || !ok {
			t.Fatalf("create month = %t, err=%v", ok, err)
		}
	}
	listedMonths, err := months.List(ctx, database, "feed-a", 2026)
	if err != nil || len(listedMonths) != 2 || listedMonths[0].ID != "jan" {
		t.Fatalf("month order = %#v, err=%v", listedMonths, err)
	}
	if err := months.SetNextRefresh(ctx, database, "jan", "2026-01-02T03:04:05+00:00"); err != nil {
		t.Fatal(err)
	}
	due, err := months.DueMonths(ctx, database)
	if err != nil || len(due) != 2 {
		t.Fatalf("due months = %#v, err=%v", due, err)
	}
	if ids, err := months.ActiveIDsForYear(ctx, database, "feed-a", ptr(int64(2026))); err != nil || len(ids) != 2 {
		t.Fatalf("active year month ids = %#v, err=%v", ids, err)
	}
	if ids, err := months.ActiveIDsForMonth(ctx, database, ptr("jan")); err != nil || len(ids) != 1 || ids[0] != "jan" {
		t.Fatalf("active month ids = %#v, err=%v", ids, err)
	}
	if scope, err := months.ActiveScope(ctx, database, "jan"); err != nil || scope == nil || scope.FeedID != "feed-a" || scope.Year != 2026 {
		t.Fatalf("month scope = %#v, err=%v", scope, err)
	}
	if target, err := months.ActiveDiscoveryTarget(ctx, database, "jan"); err != nil || target == nil || target.Provider != "yandex_disk" {
		t.Fatalf("discovery target = %#v, err=%v", target, err)
	}
	if info, err := months.ActiveExportInfo(ctx, database, "jan"); err != nil || info == nil || info.Month != 1 {
		t.Fatalf("export info = %#v, err=%v", info, err)
	}
	if err := months.RecordAttempt(ctx, database, "jan", "2026-01-02T03:04:05+00:00", "success", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := months.Get(ctx, database, "jan"); err != nil {
		t.Fatal(err)
	}
	if ok, err := years.SetActive(ctx, database, "feed-a", 2026, false); err != nil || !ok {
		t.Fatalf("archive year = %t, err=%v", ok, err)
	}
	if ids, err := months.ActiveIDsForFeed(ctx, database, "feed-a"); err != nil || len(ids) != 0 {
		t.Fatalf("archived feed month ids = %#v, err=%v", ids, err)
	}
	if ok, err := feeds.Deactivate(ctx, database, "feed-b"); err != nil || !ok {
		t.Fatalf("deactivate feed = %t, err=%v", ok, err)
	}
	if status, err := feeds.ActiveStatus(ctx, database, "feed-b"); err != nil || status == nil || *status {
		t.Fatalf("active status = %v, err=%v", status, err)
	}
	if name, err := feeds.ActiveDisplayName(ctx, database, "feed-b"); err != nil || name != nil {
		t.Fatalf("inactive feed name = %v, err=%v", name, err)
	}
}

func TestDocumentsCacheJobsAndSettings(t *testing.T) {
	database := testdb.New(t)
	ctx := context.Background()
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 1)
	doc := documents.DiscoveredDocument{SourcePath: "/article.pdf", Filename: "article.pdf", SourceURL: "https://example.test/article.pdf", ContentFingerprint: "fp1", SizeBytes: 10}
	if err := documents.UpsertDiscovered(ctx, database, "month", doc); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := database.QueryRow("SELECT id FROM source_documents").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if target, err := documents.ActiveExtractionTarget(ctx, database, id); err != nil || target == nil || target.FeedID != "feed" {
		t.Fatalf("extraction target = %#v, err=%v", target, err)
	}
	if err := documents.MarkFailure(ctx, database, id, "parse failed"); err != nil {
		t.Fatal(err)
	}
	if lastError, err := documents.LastError(ctx, database, id); err != nil || lastError == nil || *lastError != "parse failed" {
		t.Fatalf("last error = %v, err=%v", lastError, err)
	}
	if err := documents.MarkCacheRestored(ctx, database, id); err != nil {
		t.Fatal(err)
	}
	if err := documents.UpsertDiscovered(ctx, database, "month", documents.DiscoveredDocument{SourcePath: doc.SourcePath, Filename: "renamed.pdf", SourceURL: "https://example.test/new.pdf", ContentFingerprint: "fp2", SizeBytes: 20}); err != nil {
		t.Fatal(err)
	}
	listed, err := documents.ListByMonth(ctx, database, "month")
	if err != nil || len(listed) != 1 || listed[0].ID != id || listed[0].Filename != "renamed.pdf" || listed[0].ExtractionStatus != "success" {
		t.Fatalf("upserted documents = %#v, err=%v", listed, err)
	}
	if ok, err := documents.SetPromotionOverride(ctx, database, id, ptr("include")); err != nil || !ok {
		t.Fatalf("set override = %t, err=%v", ok, err)
	}
	if err := documents.MarkSuccess(ctx, database, id, "promotional"); err != nil {
		t.Fatal(err)
	}
	if err := cached_content.Upsert(ctx, database, cached_content.Input{DocumentID: id, ContentFingerprint: "fp2", ExtractedText: "longer text", FirstPageText: "longer", SanitizedHTML: "<p>longer</p>", PageCount: 2}); err != nil {
		t.Fatal(err)
	}
	if fp, err := cached_content.Fingerprint(ctx, database, id); err != nil || fp == nil || *fp != "fp2" {
		t.Fatalf("cache fingerprint = %v, err=%v", fp, err)
	}
	if metadata, err := cached_content.GetMetadata(ctx, database, id); err != nil || metadata == nil || metadata.Characters != 11 || metadata.PageCount != 2 {
		t.Fatalf("cache metadata = %#v, err=%v", metadata, err)
	}
	if err := jobs.EnqueueForce(ctx, database, "forced", "month", "feed", ptr(int64(2026)), ptr("month")); err != nil {
		t.Fatal(err)
	}
	if err := jobs.EnqueueScheduledMonth(ctx, database, "scheduled", "feed", 2026, "month"); err != nil {
		t.Fatal(err)
	}
	if pending, err := jobs.HasPendingForMonth(ctx, database, "month"); err != nil || !pending {
		t.Fatalf("pending job = %t, err=%v", pending, err)
	}
	queued, err := jobs.NextQueued(ctx, database)
	if err != nil || queued == nil || queued.ID != "forced" || !queued.Force {
		t.Fatalf("next job = %#v, err=%v", queued, err)
	}
	if err := jobs.MarkRunning(ctx, database, queued.ID); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Finish(ctx, database, queued.ID, "failed", ptr("worker error")); err != nil {
		t.Fatal(err)
	}
	if err := settings.Set(ctx, database, "proxy_url", "http://proxy.example"); err != nil {
		t.Fatal(err)
	}
	if value, err := settings.Get(ctx, database, "proxy_url"); err != nil || value == nil || *value != "http://proxy.example" {
		t.Fatalf("setting = %v, err=%v", value, err)
	}
	if err := settings.Delete(ctx, database, "proxy_url"); err != nil {
		t.Fatal(err)
	}
	if value, err := settings.Get(ctx, database, "proxy_url"); err != nil || value != nil {
		t.Fatalf("deleted setting = %v, err=%v", value, err)
	}
}

func TestForumSearchDiscoveryAndManualURLs(t *testing.T) {
	database := testdb.New(t)
	ctx := context.Background()
	if _, err := feeds.Create(ctx, database, "feed", "Feed", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := forum_searches.Create(ctx, database, "search", "feed", "winter", 2026); err != nil {
		t.Fatal(err)
	}
	if conflict, err := forum_searches.HasConflict(ctx, database, "feed", 2026, "other"); err != nil || !conflict {
		t.Fatalf("search conflict = %t, err=%v", conflict, err)
	}
	if criteria, err := forum_searches.CurrentCriteria(ctx, database, "search"); err != nil || criteria == nil || criteria.Term != "winter" {
		t.Fatalf("search criteria = %#v, err=%v", criteria, err)
	}
	if err := forum_searches.PersistDiscovery(ctx, database, "search", []forum_searches.DiscoveredThreadInput{{Title: "Thread", CanonicalURL: "https://forum.example/threads/one.1/", Month: 3}}, "2026-11-29T12:00:00+00:00"); err != nil {
		t.Fatal(err)
	}
	first, err := forum_searches.Threads(ctx, database, "search")
	if err != nil || len(first) != 1 {
		t.Fatalf("discovered threads = %#v, err=%v", first, err)
	}
	if err := forum_searches.PersistDiscovery(ctx, database, "search", []forum_searches.DiscoveredThreadInput{{Title: "Renamed", CanonicalURL: "https://forum.example/threads/one.1/", Month: 4}}, "2026-11-30T12:00:00+00:00"); err != nil {
		t.Fatal(err)
	}
	second, err := forum_searches.Threads(ctx, database, "search")
	if err != nil || len(second) != 1 || second[0].Title != "Renamed" || second[0].FirstSeenAt != first[0].FirstSeenAt {
		t.Fatalf("updated discovered threads = %#v, err=%v", second, err)
	}
	if count, err := forum_searches.SetManualURL(ctx, database, "search", 4, "https://forum.example/threads/manual.4/"); err != nil || count == 0 {
		t.Fatalf("set manual URL = %d, err=%v", count, err)
	}
	if urls, err := forum_searches.ManualURLs(ctx, database, "search"); err != nil || len(urls) != 1 || urls[0].Month != 4 {
		t.Fatalf("manual URLs = %#v, err=%v", urls, err)
	}
	if ids, err := forum_searches.DueIDs(ctx, database); err != nil || len(ids) != 1 || ids[0] != "search" {
		t.Fatalf("due searches = %#v, err=%v", ids, err)
	}
	if target, err := forum_searches.GetTarget(ctx, database, "search"); err != nil || target == nil || target.Term != "winter" {
		t.Fatalf("search target = %#v, err=%v", target, err)
	}
	if ok, err := forum_searches.Update(ctx, database, "search", "feed", "spring", 2027, true); err != nil || !ok {
		t.Fatalf("update search = %t, err=%v", ok, err)
	}
	if rows, err := forum_searches.Threads(ctx, database, "search"); err != nil || len(rows) != 0 {
		t.Fatalf("threads after criteria change = %#v, err=%v", rows, err)
	}
	if err := forum_searches.RecordFailure(ctx, database, "search", "2026-12-01T00:00:00+00:00", "offline"); err != nil {
		t.Fatal(err)
	}
	search, err := forum_searches.Get(ctx, database, "search")
	if err != nil || search == nil || search.LastResult == nil || *search.LastResult != "failure" {
		t.Fatalf("search status = %#v, err=%v", search, err)
	}
	if listed, err := forum_searches.List(ctx, database); err != nil || len(listed) != 1 {
		t.Fatalf("search list = %#v, err=%v", listed, err)
	}
	if ok, err := forum_searches.RemoveManualURL(ctx, database, "search", 4); err != nil || !ok {
		t.Fatalf("remove manual URL = %t, err=%v", ok, err)
	}
	if ok, err := forum_searches.Exists(ctx, database, "search"); err != nil || !ok {
		t.Fatalf("search exists = %t, err=%v", ok, err)
	}
	if ok, err := forum_searches.Delete(ctx, database, "search"); err != nil || !ok {
		t.Fatalf("delete search = %t, err=%v", ok, err)
	}
}

func TestOverviewReviewPublicationAndDownloadQueries(t *testing.T) {
	database := testdb.New(t)
	ctx := context.Background()
	testdb.Scope(t, database, "feed", "Ada Feed", "active-month", 2026, 1)
	testdb.Scope(t, database, "archived-feed", "Archived", "archived-month", 2026, 2)
	if ok, err := feeds.SetActive(ctx, database, "archived-feed", false); err != nil || !ok {
		t.Fatalf("archive feed = %t, err=%v", ok, err)
	}
	testdb.Document(t, database, "ready", "active-month", "/ready.pdf", "ready.pdf", "publish", "success", nil)
	testdb.Document(t, database, "promotional", "active-month", "/promo.pdf", "promo.pdf", "promotional", "success", nil)
	testdb.Document(t, database, "pending", "active-month", "/pending.pdf", "pending.pdf", "publish", "pending", nil)
	testdb.Document(t, database, "archived", "archived-month", "/old.pdf", "old.pdf", "publish", "pending", nil)
	for _, id := range []string{"ready", "promotional", "pending", "archived"} {
		testdb.Cache(t, database, id, "text for "+id, "<p>"+id+"</p>")
	}
	if summary, err := overview.GetSummary(ctx, database); err != nil || summary.SourceFolderCount != 1 || summary.NeedsReviewCount != 1 {
		t.Fatalf("overview summary = %#v, err=%v", summary, err)
	}
	activeReview, err := review_queue.List(ctx, database, false)
	if err != nil || len(activeReview) != 1 || activeReview[0].ID != "pending" || activeReview[0].Archived {
		t.Fatalf("active review queue = %#v, err=%v", activeReview, err)
	}
	archivedReview, err := review_queue.List(ctx, database, true)
	if err != nil || len(archivedReview) != 1 || archivedReview[0].ID != "archived" || !archivedReview[0].Archived {
		t.Fatalf("archived review queue = %#v, err=%v", archivedReview, err)
	}
	entries, err := publications.ExportEntries(ctx, database, ptr("feed"), ptr(int64(2026)), nil)
	if err != nil || len(entries) != 1 || entries[0].Filename != "ready.pdf" {
		t.Fatalf("export entries = %#v, err=%v", entries, err)
	}
	feed, err := publications.GetRSSFeed(ctx, database, "feed")
	if err != nil || feed == nil || feed.DisplayName != "Ada Feed" {
		t.Fatalf("RSS feed = %#v, err=%v", feed, err)
	}
	items, err := publications.RSSItems(ctx, database, "feed")
	if err != nil || len(items) != 2 {
		t.Fatalf("RSS items = %#v, err=%v", items, err)
	}
	if target, err := publications.PublicDownloadTarget(ctx, database, "ready"); err != nil || target == nil || target.FeedID != "feed" {
		t.Fatalf("public download target = %#v, err=%v", target, err)
	}
	if target, err := publications.PublicDownloadTarget(ctx, database, "promotional"); err != nil || target != nil {
		t.Fatalf("promotional target = %#v, err=%v", target, err)
	}
	if target, err := publications.ReviewDownloadTarget(ctx, database, "archived"); err != nil || target == nil {
		t.Fatalf("review download target = %#v, err=%v", target, err)
	}
}

func TestDeleteFeedCascadesThroughRepositories(t *testing.T) {
	database := testdb.New(t)
	ctx := context.Background()
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 1)
	testdb.Document(t, database, "doc", "month", "/doc.pdf", "doc.pdf", "publish", "pending", nil)
	testdb.Cache(t, database, "doc", "text", "<p>text</p>")
	if err := jobs.EnqueueForce(ctx, database, "job", "month", "feed", ptr(int64(2026)), ptr("month")); err != nil {
		t.Fatal(err)
	}
	if ok, err := feeds.Delete(ctx, database, "feed"); err != nil || !ok {
		t.Fatalf("delete feed = %t, err=%v", ok, err)
	}
	for _, table := range []string{"feed_years", "feed_months", "source_documents", "cached_content", "refresh_jobs"} {
		var count int64
		if err := database.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("%s retained %d rows after feed deletion", table, count)
		}
	}
}

func mustBool(t *testing.T, value bool, err error) bool {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func ptr[T any](value T) *T { return &value }
