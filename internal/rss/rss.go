// Package rss renders public feed documents with the source RSS byte format.
package rss

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories/publications"
)

var ErrNotFound = errors.New("RSS feed not found")

type Formatter interface {
	FilenameDisplayTitle(filename string) string
	NormalizeArticleHeadingHTML(html, filename string) string
}

func RenderAt(ctx context.Context, database *sql.DB, feedID, baseURL string, now time.Time, formatter Formatter) (string, error) {
	if formatter == nil {
		return "", errors.New("RSS formatter is unavailable")
	}
	feed, err := publications.GetRSSFeed(ctx, database, feedID)
	if err != nil {
		return "", fmt.Errorf("load RSS feed: %w", err)
	}
	if feed == nil {
		return "", ErrNotFound
	}
	items, err := publications.RSSItems(ctx, database, feed.ID)
	if err != nil {
		return "", fmt.Errorf("load RSS items: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	selfURL := baseURL + "/feeds/" + feed.ID
	xml := fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<rss version=\"2.0\" xmlns:atom=\"http://www.w3.org/2005/Atom\" xmlns:content=\"http://purl.org/rss/1.0/modules/content/\"><channel><title>%s</title><link>%s</link><description>%s</description><atom:link href=\"%s\" rel=\"self\" type=\"application/rss+xml\"/><lastBuildDate>%s</lastBuildDate>",
		xmlEscape(feed.DisplayName), xmlEscape(selfURL), xmlEscape(feed.Description), xmlEscape(selfURL), formatRFC2822(now))
	for _, item := range items {
		content := formatter.NormalizeArticleHeadingHTML(item.SanitizedHTML, item.Filename)
		title := formatter.FilenameDisplayTitle(item.Filename)
		date := itemDate(item, now)
		downloadURL := baseURL + "/documents/" + item.ID + "/download"
		xml += fmt.Sprintf("<item><title>%s</title><link>%s</link><guid isPermaLink=\"false\">%s</guid><pubDate>%s</pubDate><description><![CDATA[%s]]></description><content:encoded><![CDATA[%s]]></content:encoded></item>",
			xmlEscape(title), xmlEscape(downloadURL), xmlEscape(item.ID), formatRFC2822(date), content, content)
	}
	return xml + "</channel></rss>", nil
}

func itemDate(item publications.RSSItem, now time.Time) time.Time {
	if date, ok := parsePublicationDate(item.Filename); ok {
		return date
	}
	if item.PublicationDate != nil {
		if date, ok := parseDate(*item.PublicationDate); ok {
			return date
		}
	}
	if item.ProviderModifiedAt != nil {
		if date, err := time.Parse(time.RFC3339Nano, *item.ProviderModifiedAt); err == nil {
			return date.UTC()
		}
		if seconds, err := parseUnixSeconds(*item.ProviderModifiedAt); err == nil {
			return time.Unix(seconds, 0).UTC()
		}
	}
	if date, err := time.ParseInLocation("2006-01-02 15:04:05", item.DiscoveredAt, time.UTC); err == nil {
		return date.UTC()
	}
	return now.UTC()
}

func parsePublicationDate(filename string) (time.Time, bool) {
	for start := 0; start < len(filename); {
		_, width := utf8.DecodeRuneInString(filename[start:])
		for _, candidate := range []struct {
			length int
			layout string
		}{{10, "2006-01-02"}, {10, "2006.01.02"}, {8, "20060102"}} {
			end := start + candidate.length
			if end > len(filename) || !utf8.ValidString(filename[start:end]) {
				continue
			}
			if date, err := time.Parse(candidate.layout, filename[start:end]); err == nil {
				return date.UTC(), true
			}
		}
		if width == 0 {
			break
		}
		start += width
	}
	return time.Time{}, false
}

func parseDate(value string) (time.Time, bool) {
	if date, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return date.UTC(), true
	}
	if date, err := time.Parse("2006-01-02", value); err == nil {
		return date.UTC(), true
	}
	return time.Time{}, false
}

func parseUnixSeconds(value string) (int64, error) {
	return strconv.ParseInt(value, 10, 64)
}

func formatRFC2822(value time.Time) string {
	return value.UTC().Format("Mon, 2 Jan 2006 15:04:05 -0700")
}

func xmlEscape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;").Replace(value)
}
