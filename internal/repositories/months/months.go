// Package months implements repository operations for feed months.
package months

import (
	"context"
	"database/sql"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/predicates"
)

type Month struct {
	ID            string  `json:"id"`
	FeedID        string  `json:"feed_id"`
	Year          int64   `json:"year"`
	Month         int64   `json:"month"`
	Provider      string  `json:"provider"`
	SourceURL     string  `json:"source_url"`
	Active        bool    `json:"active"`
	LastAttemptAt *string `json:"last_attempt_at"`
	NextRefreshAt *string `json:"next_refresh_at"`
	LastResult    *string `json:"last_result"`
	LastError     *string `json:"last_error"`
}

type DueMonth struct {
	ID              string
	FeedID          string
	Year            int64
	Month           int64
	OverrideSeconds *int64
	NextRefreshAt   *string
}

type Scope struct {
	FeedID string
	Year   int64
}
type DiscoveryTarget struct{ Provider, SourceURL, FeedID string }
type ExportInfo struct {
	FeedName    string
	Year, Month int64
}

const monthColumns = "id, feed_id, year, month, provider, source_url, active, last_attempt_at, next_refresh_at, last_result, last_error"

func List(ctx context.Context, database *sql.DB, feedID string, year int64) ([]Month, error) {
	return repositories.Collect(ctx, database,
		"SELECT "+monthColumns+" FROM feed_months WHERE feed_id = ? AND year = ? ORDER BY month", []any{feedID, year},
		func(rows *sql.Rows) (Month, error) { return scanMonth(rows) })
}

func Get(ctx context.Context, database *sql.DB, id string) (*Month, error) {
	month, err := scanMonth(database.QueryRowContext(ctx, "SELECT "+monthColumns+" FROM feed_months WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &month, nil
}

type scanner interface{ Scan(...any) error }

func scanMonth(row scanner) (Month, error) {
	var month Month
	var lastAttempt, nextRefresh, lastResult, lastError sql.NullString
	err := row.Scan(&month.ID, &month.FeedID, &month.Year, &month.Month, &month.Provider, &month.SourceURL, &month.Active, &lastAttempt, &nextRefresh, &lastResult, &lastError)
	if lastAttempt.Valid {
		month.LastAttemptAt = &lastAttempt.String
	}
	if nextRefresh.Valid {
		month.NextRefreshAt = &nextRefresh.String
	}
	if lastResult.Valid {
		month.LastResult = &lastResult.String
	}
	if lastError.Valid {
		month.LastError = &lastError.String
	}
	return month, err
}

func Create(ctx context.Context, database *sql.DB, id, feedID string, year, month int64, provider, sourceURL string) (bool, error) {
	result, err := database.ExecContext(ctx,
		"INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) SELECT ?, y.feed_id, y.year, ?, ?, ? FROM feed_years y JOIN feeds f ON f.id=y.feed_id WHERE y.feed_id=? AND y.year=? AND y.active=1 AND f.active=1",
		id, month, provider, sourceURL, feedID, year,
	)
	return repositories.Changed(result, err)
}

func SetActive(ctx context.Context, database *sql.DB, id string, active bool) (bool, error) {
	result, err := database.ExecContext(ctx, "UPDATE feed_months SET active=? WHERE id=?", active, id)
	return repositories.Changed(result, err)
}

func Delete(ctx context.Context, database *sql.DB, id string) (bool, error) {
	result, err := database.ExecContext(ctx, "DELETE FROM feed_months WHERE id=?", id)
	return repositories.Changed(result, err)
}

func ActiveScope(ctx context.Context, database *sql.DB, id string) (*Scope, error) {
	var value Scope
	err := database.QueryRowContext(ctx,
		"SELECT m.feed_id,m.year FROM feed_months m JOIN feeds f ON f.id=m.feed_id JOIN feed_years y ON y.feed_id=m.feed_id AND y.year=m.year WHERE m.id=? AND m.active=1 AND y.active=1 AND f.active=1", id,
	).Scan(&value.FeedID, &value.Year)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func ActiveDiscoveryTarget(ctx context.Context, database *sql.DB, id string) (*DiscoveryTarget, error) {
	var value DiscoveryTarget
	err := database.QueryRowContext(ctx,
		"SELECT fm.provider, fm.source_url, fm.feed_id FROM feed_months fm JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE fm.id=? AND fm.active=1 AND fy.active=1 AND f.active=1", id,
	).Scan(&value.Provider, &value.SourceURL, &value.FeedID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func ActiveExportInfo(ctx context.Context, database *sql.DB, id string) (*ExportInfo, error) {
	var value ExportInfo
	err := database.QueryRowContext(ctx,
		"SELECT f.display_name, fy.year, fm.month FROM feed_months fm JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE fm.id=? AND fm.active=1 AND fy.active=1 AND f.active=1", id,
	).Scan(&value.FeedName, &value.Year, &value.Month)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func LinkedMonths(ctx context.Context, database *sql.DB, feedID string, year int64) ([]int64, error) {
	return repositories.Collect(ctx, database,
		"SELECT month FROM feed_months WHERE feed_id=? AND year=?", []any{feedID, year},
		func(rows *sql.Rows) (int64, error) { var month int64; err := rows.Scan(&month); return month, err })
}

func DueMonths(ctx context.Context, database *sql.DB) ([]DueMonth, error) {
	query := "SELECT fm.id, fm.feed_id, fm.year, fm.month, f.refresh_interval_seconds, fm.next_refresh_at FROM feed_months fm JOIN feeds f ON f.id=fm.feed_id JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year WHERE " + predicates.ActiveScope
	return repositories.Collect(ctx, database, query, nil, func(rows *sql.Rows) (DueMonth, error) {
		var value DueMonth
		var override sql.NullInt64
		var nextString sql.NullString
		err := rows.Scan(&value.ID, &value.FeedID, &value.Year, &value.Month, &override, &nextString)
		if override.Valid {
			number := override.Int64
			value.OverrideSeconds = &number
		}
		if nextString.Valid {
			value.NextRefreshAt = &nextString.String
		}
		return value, err
	})
}

func ClearNextRefresh(ctx context.Context, database *sql.DB, id string) error {
	_, err := database.ExecContext(ctx, "UPDATE feed_months SET next_refresh_at=NULL WHERE id=?", id)
	return err
}

func SetNextRefresh(ctx context.Context, database *sql.DB, id, timestamp string) error {
	_, err := database.ExecContext(ctx, "UPDATE feed_months SET next_refresh_at=? WHERE id=?", timestamp, id)
	return err
}

func ActiveIDsForMonth(ctx context.Context, database *sql.DB, monthID *string) ([]string, error) {
	query := "SELECT fm.id FROM feed_months fm JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE fm.id=? AND " + predicates.ActiveScope
	return collectStrings(ctx, database, query, monthID)
}

func ActiveIDsForYear(ctx context.Context, database *sql.DB, feedID string, year *int64) ([]string, error) {
	query := "SELECT fm.id FROM feed_months fm JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE fm.feed_id=? AND fm.year=? AND " + predicates.ActiveScope + " ORDER BY fm.month"
	return collectStrings(ctx, database, query, feedID, year)
}

func ActiveIDsForFeed(ctx context.Context, database *sql.DB, feedID string) ([]string, error) {
	query := "SELECT fm.id FROM feed_months fm JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year JOIN feeds f ON f.id=fm.feed_id WHERE fm.feed_id=? AND " + predicates.ActiveScope + " ORDER BY fm.year,fm.month"
	return collectStrings(ctx, database, query, feedID)
}

func collectStrings(ctx context.Context, database *sql.DB, query string, args ...any) ([]string, error) {
	return repositories.Collect(ctx, database, query, args, func(rows *sql.Rows) (string, error) { var value string; err := rows.Scan(&value); return value, err })
}

func RecordAttempt(ctx context.Context, database *sql.DB, id, now, result string, lastError *string) error {
	_, err := database.ExecContext(ctx, "UPDATE feed_months SET last_attempt_at=?,last_result=?,last_error=? WHERE id=?", now, result, lastError, id)
	return err
}
