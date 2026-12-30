// Package years implements repository operations for feed years.
package years

import (
	"context"
	"database/sql"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
)

type Year struct {
	FeedID string `json:"feed_id"`
	Year   int64  `json:"year"`
	Active bool   `json:"active"`
}

type ExportInfo struct {
	FeedName string
	Year     int64
}

func List(ctx context.Context, database *sql.DB, feedID string) ([]Year, error) {
	return repositories.Collect(ctx, database,
		"SELECT feed_id, year, active FROM feed_years WHERE feed_id = ? ORDER BY year DESC", []any{feedID},
		func(rows *sql.Rows) (Year, error) {
			var year Year
			err := rows.Scan(&year.FeedID, &year.Year, &year.Active)
			return year, err
		})
}

func Create(ctx context.Context, database *sql.DB, feedID string, year int64) (bool, error) {
	result, err := database.ExecContext(ctx,
		"INSERT INTO feed_years (feed_id, year) SELECT id, ? FROM feeds WHERE id = ? AND active = 1", year, feedID,
	)
	return repositories.Changed(result, err)
}

func SetActive(ctx context.Context, database *sql.DB, feedID string, year int64, active bool) (bool, error) {
	result, err := database.ExecContext(ctx, "UPDATE feed_years SET active=? WHERE feed_id=? AND year=?", active, feedID, year)
	return repositories.Changed(result, err)
}

func Delete(ctx context.Context, database *sql.DB, feedID string, year int64) (bool, error) {
	result, err := database.ExecContext(ctx, "DELETE FROM feed_years WHERE feed_id=? AND year=?", feedID, year)
	return repositories.Changed(result, err)
}

func ExistsActive(ctx context.Context, database *sql.DB, feedID string, year int64) (bool, error) {
	return repositories.Exists(ctx, database,
		"SELECT EXISTS(SELECT 1 FROM feed_years y JOIN feeds f ON f.id=y.feed_id WHERE y.feed_id=? AND y.year=? AND y.active=1 AND f.active=1)", feedID, year)
}

func ActiveExportInfo(ctx context.Context, database *sql.DB, feedID string, year int64) (*ExportInfo, error) {
	var info ExportInfo
	err := database.QueryRowContext(ctx,
		"SELECT f.display_name, fy.year FROM feeds f JOIN feed_years fy ON fy.feed_id=f.id WHERE f.id=? AND fy.year=? AND f.active=1 AND fy.active=1",
		feedID, year,
	).Scan(&info.FeedName, &info.Year)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &info, nil
}
