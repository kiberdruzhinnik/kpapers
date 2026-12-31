// Package overview implements summary queries for the management dashboard.
package overview

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories/predicates"
)

type Summary struct {
	SourceFolderCount int64 `json:"source_folder_count"`
	NeedsReviewCount  int64 `json:"needs_review_count"`
}

func GetSummary(ctx context.Context, database *sql.DB) (Summary, error) {
	query := fmt.Sprintf("SELECT (SELECT COUNT(*) FROM feed_months fm JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE %s) AS source_folder_count, (SELECT COUNT(*) FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE %s AND (%s)) AS needs_review_count", predicates.ActiveScope, predicates.ActiveScope, predicates.NeedsReview)
	var value Summary
	err := database.QueryRowContext(ctx, query).Scan(&value.SourceFolderCount, &value.NeedsReviewCount)
	return value, err
}
