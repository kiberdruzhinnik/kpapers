// Package documents implements source-document queries.
package documents

import (
	"context"
	"database/sql"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/predicates"
)

type SourceDocument struct {
	ID                        string  `json:"id"`
	Filename                  string  `json:"filename"`
	SourceURL                 string  `json:"source_url"`
	PromotionalClassification string  `json:"promotional_classification"`
	PromotionalOverride       *string `json:"promotional_override"`
	ExtractionStatus          string  `json:"extraction_status"`
	LastError                 *string `json:"last_error"`
}

type ExtractionTarget struct {
	Provider           string
	SourceURL          string
	SourcePath         string
	Filename           string
	SizeBytes          int64
	ContentFingerprint string
	FeedID             string
}

type DiscoveredDocument struct {
	ProviderFileID     *string
	SourcePath         string
	Filename           string
	SourceURL          string
	ContentFingerprint string
	SizeBytes          int64
	ProviderModifiedAt *string
}

func ListByMonth(ctx context.Context, database *sql.DB, monthID string) ([]SourceDocument, error) {
	return repositories.Collect(ctx, database,
		"SELECT id, filename, source_url, promotional_classification, promotional_override, extraction_status, last_error FROM source_documents WHERE month_id=? ORDER BY filename", []any{monthID},
		func(rows *sql.Rows) (SourceDocument, error) {
			var value SourceDocument
			var override, lastError sql.NullString
			err := rows.Scan(&value.ID, &value.Filename, &value.SourceURL, &value.PromotionalClassification, &override, &value.ExtractionStatus, &lastError)
			if override.Valid {
				value.PromotionalOverride = &override.String
			}
			if lastError.Valid {
				value.LastError = &lastError.String
			}
			return value, err
		})
}

func SetPromotionOverride(ctx context.Context, database *sql.DB, documentID string, override *string) (bool, error) {
	result, err := database.ExecContext(ctx,
		"UPDATE source_documents SET promotional_override=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", override, documentID,
	)
	return repositories.Changed(result, err)
}

func ActiveExtractionTarget(ctx context.Context, database *sql.DB, documentID string) (*ExtractionTarget, error) {
	query := "SELECT fm.provider, fm.source_url, sd.source_path, sd.filename, sd.size_bytes, sd.content_fingerprint, f.id FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE sd.id=? AND " + predicates.ActiveScope
	var value ExtractionTarget
	err := database.QueryRowContext(ctx, query, documentID).Scan(&value.Provider, &value.SourceURL, &value.SourcePath, &value.Filename, &value.SizeBytes, &value.ContentFingerprint, &value.FeedID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func UpsertDiscovered(ctx context.Context, database *sql.DB, monthID string, document DiscoveredDocument) error {
	id, err := repositories.NewID()
	if err != nil {
		return err
	}
	_, err = database.ExecContext(ctx,
		"INSERT INTO source_documents (id, month_id, provider_file_id, source_path, filename, source_url, content_fingerprint, size_bytes, provider_modified_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(month_id, source_path) DO UPDATE SET provider_file_id=excluded.provider_file_id, filename=excluded.filename, source_url=excluded.source_url, content_fingerprint=excluded.content_fingerprint, size_bytes=excluded.size_bytes, provider_modified_at=excluded.provider_modified_at, updated_at=CURRENT_TIMESTAMP",
		id, monthID, document.ProviderFileID, document.SourcePath, document.Filename, document.SourceURL, document.ContentFingerprint, document.SizeBytes, document.ProviderModifiedAt,
	)
	return err
}

func MarkSuccess(ctx context.Context, database *sql.DB, documentID, classification string) error {
	_, err := database.ExecContext(ctx,
		"UPDATE source_documents SET extraction_status='success', promotional_classification=?, last_error=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?", classification, documentID,
	)
	return err
}

func MarkCacheRestored(ctx context.Context, database *sql.DB, documentID string) error {
	_, err := database.ExecContext(ctx,
		"UPDATE source_documents SET extraction_status='success', last_error=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?", documentID,
	)
	return err
}

func MarkFailure(ctx context.Context, database *sql.DB, documentID, message string) error {
	_, err := database.ExecContext(ctx,
		"UPDATE source_documents SET extraction_status='failure', last_error=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", message, documentID,
	)
	return err
}

func LastError(ctx context.Context, database *sql.DB, documentID string) (*string, error) {
	var value sql.NullString
	if err := database.QueryRowContext(ctx, "SELECT last_error FROM source_documents WHERE id=?", documentID).Scan(&value); err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	if !value.Valid {
		return nil, nil
	}
	return &value.String, nil
}
