// Package cached_content implements extracted-content cache queries.
package cached_content

import (
	"context"
	"database/sql"
)

type Metadata struct {
	Characters    int64
	PageCount     int64
	FirstPageText string
}

type Input struct {
	DocumentID         string
	ContentFingerprint string
	ExtractedText      string
	FirstPageText      string
	SanitizedHTML      string
	PageCount          int64
}

func Fingerprint(ctx context.Context, database *sql.DB, documentID string) (*string, error) {
	var value string
	if err := database.QueryRowContext(ctx, "SELECT content_fingerprint FROM cached_content WHERE document_id = ?", documentID).Scan(&value); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &value, nil
}

func GetMetadata(ctx context.Context, database *sql.DB, documentID string) (*Metadata, error) {
	var value Metadata
	err := database.QueryRowContext(ctx,
		"SELECT length(extracted_text), page_count, first_page_text FROM cached_content WHERE document_id = ?", documentID,
	).Scan(&value.Characters, &value.PageCount, &value.FirstPageText)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func Upsert(ctx context.Context, database *sql.DB, content Input) error {
	_, err := database.ExecContext(ctx,
		"INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(document_id) DO UPDATE SET content_fingerprint=excluded.content_fingerprint, extracted_text=excluded.extracted_text, first_page_text=excluded.first_page_text, sanitized_html=excluded.sanitized_html, page_count=excluded.page_count, processed_at=CURRENT_TIMESTAMP",
		content.DocumentID, content.ContentFingerprint, content.ExtractedText, content.FirstPageText, content.SanitizedHTML, content.PageCount,
	)
	return err
}
