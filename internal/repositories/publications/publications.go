// Package publications implements publication, RSS, and download target queries.
package publications

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/predicates"
)

type ExportEntry struct {
	Filename      string
	ExtractedText string
	SanitizedHTML string
	Year          int64
	Month         int64
}

type RSSFeed struct {
	ID          string
	DisplayName string
	Description string
}

type RSSItem struct {
	ID                 string
	Filename           string
	PublicationDate    *string
	ProviderModifiedAt *string
	DiscoveredAt       string
	SanitizedHTML      string
}

type DownloadTarget struct {
	Provider   string
	SourceURL  string
	SourcePath string
	FeedID     string
}

func ExportEntries(ctx context.Context, database *sql.DB, feedID *string, year *int64, monthID *string) ([]ExportEntry, error) {
	query := fmt.Sprintf("SELECT sd.filename, cc.extracted_text, cc.sanitized_html, fy.year, fm.month FROM source_documents sd JOIN cached_content cc ON cc.document_id=sd.id JOIN feed_months fm ON fm.id=sd.month_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE %s AND sd.extraction_status='success' AND %s AND (?1 IS NULL OR f.id=?1) AND (?2 IS NULL OR fy.year=?2) AND (?3 IS NULL OR fm.id=?3) ORDER BY f.display_name, fy.year, fm.month, sd.filename, sd.source_path", predicates.ActiveScope, predicates.Publishable)
	return repositories.Collect(ctx, database, query, []any{feedID, year, monthID}, func(rows *sql.Rows) (ExportEntry, error) {
		var value ExportEntry
		err := rows.Scan(&value.Filename, &value.ExtractedText, &value.SanitizedHTML, &value.Year, &value.Month)
		return value, err
	})
}

func GetRSSFeed(ctx context.Context, database *sql.DB, feedID string) (*RSSFeed, error) {
	var value RSSFeed
	err := database.QueryRowContext(ctx,
		"SELECT id, display_name, description FROM feeds WHERE id=? AND active=1", feedID,
	).Scan(&value.ID, &value.DisplayName, &value.Description)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func RSSItems(ctx context.Context, database *sql.DB, feedID string) ([]RSSItem, error) {
	query := fmt.Sprintf("SELECT sd.id, sd.filename, sd.publication_date, sd.provider_modified_at, sd.discovered_at, cc.sanitized_html FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id JOIN cached_content cc ON cc.document_id=sd.id WHERE fm.feed_id=? AND %s AND %s ORDER BY COALESCE(sd.publication_date, sd.provider_modified_at, sd.discovered_at) DESC", predicates.ActiveScope, predicates.Publishable)
	return repositories.Collect(ctx, database, query, []any{feedID}, func(rows *sql.Rows) (RSSItem, error) {
		var value RSSItem
		var publicationDate, providerModified sql.NullString
		err := rows.Scan(&value.ID, &value.Filename, &publicationDate, &providerModified, &value.DiscoveredAt, &value.SanitizedHTML)
		if publicationDate.Valid {
			value.PublicationDate = &publicationDate.String
		}
		if providerModified.Valid {
			value.ProviderModifiedAt = &providerModified.String
		}
		return value, err
	})
}

func PublicDownloadTarget(ctx context.Context, database *sql.DB, documentID string) (*DownloadTarget, error) {
	query := fmt.Sprintf("SELECT fm.provider, fm.source_url, sd.source_path, fm.feed_id FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id JOIN cached_content cc ON cc.document_id=sd.id WHERE sd.id=? AND %s AND %s", predicates.ActiveScope, predicates.Publishable)
	return getDownloadTarget(ctx, database, query, documentID)
}

func ReviewDownloadTarget(ctx context.Context, database *sql.DB, documentID string) (*DownloadTarget, error) {
	return getDownloadTarget(ctx, database,
		"SELECT fm.provider, fm.source_url, sd.source_path, fm.feed_id FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id WHERE sd.id=?", documentID)
}

func getDownloadTarget(ctx context.Context, database *sql.DB, query, documentID string) (*DownloadTarget, error) {
	var value DownloadTarget
	err := database.QueryRowContext(ctx, query, documentID).Scan(&value.Provider, &value.SourceURL, &value.SourcePath, &value.FeedID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}
