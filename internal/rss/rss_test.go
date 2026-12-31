package rss

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories/publications"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

type testFormatter struct{}

func (testFormatter) FilenameDisplayTitle(filename string) string {
	return strings.TrimSuffix(filename, ".pdf")
}

func (testFormatter) NormalizeArticleHeadingHTML(html, _ string) string { return html }

func TestPublicationDateParserHandlesSupportedFormatsAndInvalidDates(t *testing.T) {
	for _, value := range []struct {
		filename string
		want     string
	}{
		{"2026-11-06 article.pdf", "2026-11-06"},
		{"issue_2026.11.06.pdf", "2026-11-06"},
		{"20261106 update.pdf", "2026-11-06"},
		{"📄2026-11-06.pdf", "2026-11-06"},
	} {
		date, ok := parsePublicationDate(value.filename)
		if !ok || date.Format("2006-01-02") != value.want {
			t.Errorf("parsePublicationDate(%q) = %s, %t", value.filename, date.Format("2006-01-02"), ok)
		}
	}
	for _, filename := range []string{"2026-02-30.pdf", "no-date.pdf"} {
		if _, ok := parsePublicationDate(filename); ok {
			t.Errorf("parsePublicationDate(%q) unexpectedly succeeded", filename)
		}
	}
}

func TestParseDateAcceptsRFC3339AndDateOnly(t *testing.T) {
	for _, value := range []struct {
		input string
		want  string
	}{
		{"2026-11-06T15:04:05+03:00", "2026-11-06T12:04:05Z"},
		{"2026-11-06", "2026-11-06T00:00:00Z"},
	} {
		date, ok := parseDate(value.input)
		if !ok || date.Format(time.RFC3339) != value.want {
			t.Errorf("parseDate(%q) = %s, %t", value.input, date.Format(time.RFC3339), ok)
		}
	}
	if _, ok := parseDate("2026-02-30"); ok {
		t.Fatal("invalid calendar date was accepted")
	}
}

func TestItemDateUsesFilenamePublicationProviderAndDiscoveryPriority(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	publication := "2026-12-10"
	modified := "2026-12-20T15:04:05+00:00"
	item := testRSSItem("2026-12-01 article.pdf")
	item.PublicationDate, item.ProviderModifiedAt = &publication, &modified
	item.DiscoveredAt = "2026-12-25 01:02:03"
	if got := itemDate(item, now); !got.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("filename date priority = %s", got)
	}
	item.Filename = "article.pdf"
	if got := itemDate(item, now); !got.Equal(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("publication date priority = %s", got)
	}
	item.PublicationDate = nil
	if got := itemDate(item, now); !got.Equal(time.Date(2026, 12, 20, 15, 4, 5, 0, time.UTC)) {
		t.Fatalf("provider timestamp priority = %s", got)
	}
	item.ProviderModifiedAt = nil
	if got := itemDate(item, now); !got.Equal(time.Date(2026, 12, 25, 1, 2, 3, 0, time.UTC)) {
		t.Fatalf("discovery timestamp priority = %s", got)
	}
	unixSeconds := "1797782400"
	item.ProviderModifiedAt = &unixSeconds
	if got := itemDate(item, now); !got.Equal(time.Unix(1797782400, 0).UTC()) {
		t.Fatalf("Unix provider timestamp = %s", got)
	}
	item.ProviderModifiedAt = nil
	item.DiscoveredAt = "bad timestamp"
	if got := itemDate(item, now); !got.Equal(now) {
		t.Fatalf("fallback date = %s, want %s", got, now)
	}
}

func TestXMLEscapingCoversMarkupQuotesAndAmpersands(t *testing.T) {
	if got, want := xmlEscape(`<tag a="x">&'`), `&lt;tag a=&quot;x&quot;&gt;&amp;&apos;`; got != want {
		t.Fatalf("xmlEscape() = %q, want %q", got, want)
	}
}

func TestRenderAtMatchesExactFeedXMLShape(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Alpha & <Friends>", "month", 2026, 12)
	testdb.Document(t, database, "doc&1", "month", "/source.pdf", "2026-12-01 A <B> & C.pdf", "publish", "success", nil)
	testdb.Cache(t, database, "doc&1", "source text", "<h2>First</h2>\n<p>Body &amp; text</p>")
	if _, err := database.ExecContext(context.Background(), "UPDATE feeds SET description=? WHERE id=?", `A "quote" & 'friend'`, "feed"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(context.Background(), "UPDATE source_documents SET publication_date=? WHERE id=?", "2026-12-10", "doc&1"); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 25, 12, 34, 56, 0, time.UTC)
	got, err := RenderAt(context.Background(), database, "feed", "https://kpapers.example/", now, testFormatter{})
	if err != nil {
		t.Fatal(err)
	}
	want := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<rss version=\"2.0\" xmlns:atom=\"http://www.w3.org/2005/Atom\" xmlns:content=\"http://purl.org/rss/1.0/modules/content/\"><channel>" +
		"<title>Alpha &amp; &lt;Friends&gt;</title><link>https://kpapers.example/feeds/feed</link><description>A &quot;quote&quot; &amp; &apos;friend&apos;</description>" +
		"<atom:link href=\"https://kpapers.example/feeds/feed\" rel=\"self\" type=\"application/rss+xml\"/><lastBuildDate>Fri, 25 Dec 2026 12:34:56 +0000</lastBuildDate>" +
		"<item><title>2026-12-01 A &lt;B&gt; &amp; C</title><link>https://kpapers.example/documents/doc&amp;1/download</link><guid isPermaLink=\"false\">doc&amp;1</guid><pubDate>Tue, 1 Dec 2026 00:00:00 +0000</pubDate>" +
		"<description><![CDATA[<h2>First</h2>\n<p>Body &amp; text</p>]]></description><content:encoded><![CDATA[<h2>First</h2>\n<p>Body &amp; text</p>]]></content:encoded></item></channel></rss>"
	if got != want {
		t.Fatalf("RenderAt() XML mismatch\n got: %s\nwant: %s", got, want)
	}
}

func TestRenderAtReportsMissingFeed(t *testing.T) {
	database := testdb.New(t)
	if _, err := RenderAt(context.Background(), database, "missing", "https://kpapers.example", time.Now(), testFormatter{}); err != ErrNotFound {
		t.Fatalf("RenderAt() missing feed error = %v", err)
	}
}

func testRSSItem(filename string) publications.RSSItem {
	return publications.RSSItem{Filename: filename}
}
