// Package review_queue implements management review queries.
package review_queue

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/predicates"
)

type Document struct {
	ID                        string  `json:"id"`
	Filename                  string  `json:"filename"`
	SourceURL                 string  `json:"source_url"`
	PromotionalClassification string  `json:"promotional_classification"`
	PromotionalOverride       *string `json:"promotional_override"`
	ExtractionStatus          string  `json:"extraction_status"`
	LastError                 *string `json:"last_error"`
	FeedID                    string  `json:"feed_id"`
	FeedName                  string  `json:"feed_name"`
	Year                      int64   `json:"year"`
	Month                     int64   `json:"month"`
	MonthID                   string  `json:"month_id"`
	Archived                  bool    `json:"archived"`
}

func List(ctx context.Context, database *sql.DB, archived bool) ([]Document, error) {
	query := fmt.Sprintf("SELECT sd.id, sd.filename, sd.source_url, sd.promotional_classification, sd.promotional_override, sd.extraction_status, sd.last_error, f.id, f.display_name, fy.year, fm.month, fm.id, %s FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE (%s) AND %s=? ORDER BY f.display_name, fy.year DESC, fm.month, sd.filename", predicates.Archived, predicates.NeedsReview, predicates.Archived)
	return repositories.Collect(ctx, database, query, []any{archived}, func(rows *sql.Rows) (Document, error) {
		var value Document
		var override, lastError sql.NullString
		err := rows.Scan(&value.ID, &value.Filename, &value.SourceURL, &value.PromotionalClassification, &override, &value.ExtractionStatus, &lastError, &value.FeedID, &value.FeedName, &value.Year, &value.Month, &value.MonthID, &value.Archived)
		if override.Valid {
			value.PromotionalOverride = &override.String
		}
		if lastError.Valid {
			value.LastError = &lastError.String
		}
		return value, err
	})
}
