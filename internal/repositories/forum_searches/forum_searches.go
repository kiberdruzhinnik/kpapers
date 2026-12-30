// Package forum_searches implements forum search and discovery persistence.
package forum_searches

import (
	"context"
	"database/sql"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
)

type Search struct {
	ID            string  `json:"id"`
	FeedID        string  `json:"feed_id"`
	FeedName      string  `json:"feed_name"`
	Term          string  `json:"term"`
	Year          int64   `json:"year"`
	LastAttemptAt *string `json:"last_attempt_at"`
	LastResult    *string `json:"last_result"`
	LastError     *string `json:"last_error"`
}

type DiscoveredThread struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	CanonicalURL string `json:"canonical_url"`
	Month        int64  `json:"month"`
	FirstSeenAt  string `json:"first_seen_at"`
	LastSeenAt   string `json:"last_seen_at"`
}

type DiscoveredThreadInput struct {
	Title        string
	CanonicalURL string
	Month        int64
}

type Criteria struct {
	FeedID, Term string
	Year         int64
}
type Target struct {
	Term, FeedID string
	Year         int64
}
type ManualURL struct {
	Month int64
	URL   string
}

const searchColumns = "s.id, s.feed_id, f.display_name, s.term, s.year, s.last_attempt_at, s.last_result, s.last_error"

func Get(ctx context.Context, database *sql.DB, id string) (*Search, error) {
	return scanSearch(database.QueryRowContext(ctx,
		"SELECT "+searchColumns+" FROM feed_searches s JOIN feeds f ON f.id=s.feed_id WHERE s.id=?", id))
}

type scanner interface{ Scan(...any) error }

func scanSearch(row scanner) (*Search, error) {
	var value Search
	var lastAttempt, lastResult, lastError sql.NullString
	err := row.Scan(&value.ID, &value.FeedID, &value.FeedName, &value.Term, &value.Year, &lastAttempt, &lastResult, &lastError)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if lastAttempt.Valid {
		value.LastAttemptAt = &lastAttempt.String
	}
	if lastResult.Valid {
		value.LastResult = &lastResult.String
	}
	if lastError.Valid {
		value.LastError = &lastError.String
	}
	return &value, nil
}

func List(ctx context.Context, database *sql.DB) ([]Search, error) {
	return repositories.Collect(ctx, database,
		"SELECT "+searchColumns+" FROM feed_searches s JOIN feeds f ON f.id=s.feed_id ORDER BY f.display_name, s.created_at", nil,
		func(rows *sql.Rows) (Search, error) {
			value, err := scanSearch(rows)
			if err != nil {
				return Search{}, err
			}
			return *value, nil
		})
}

func Create(ctx context.Context, database *sql.DB, id, feedID, term string, year int64) error {
	_, err := database.ExecContext(ctx, "INSERT INTO feed_searches (id, feed_id, term, year) VALUES (?, ?, ?, ?)", id, feedID, term, year)
	return err
}

func CurrentCriteria(ctx context.Context, database *sql.DB, id string) (*Criteria, error) {
	var value Criteria
	err := database.QueryRowContext(ctx, "SELECT feed_id, term, year FROM feed_searches WHERE id=?", id).Scan(&value.FeedID, &value.Term, &value.Year)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func HasConflict(ctx context.Context, database *sql.DB, feedID string, year int64, excludeID string) (bool, error) {
	return repositories.Exists(ctx, database,
		"SELECT EXISTS(SELECT 1 FROM feed_searches WHERE feed_id=? AND year=? AND id<>?)", feedID, year, excludeID)
}

func Update(ctx context.Context, database *sql.DB, id, feedID, term string, year int64, criteriaChanged bool) (bool, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx,
		"UPDATE feed_searches SET feed_id=?, term=?, year=?, last_attempt_at=CASE WHEN ? THEN NULL ELSE last_attempt_at END, last_result=CASE WHEN ? THEN NULL ELSE last_result END, last_error=CASE WHEN ? THEN NULL ELSE last_error END, updated_at=CURRENT_TIMESTAMP WHERE id=?",
		feedID, term, year, criteriaChanged, criteriaChanged, criteriaChanged, id,
	)
	changed, err := repositories.Changed(result, err)
	if err != nil || !changed {
		return changed, err
	}
	if criteriaChanged {
		if _, err := tx.ExecContext(ctx, "DELETE FROM discovered_threads WHERE search_id=?", id); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func Delete(ctx context.Context, database *sql.DB, id string) (bool, error) {
	result, err := database.ExecContext(ctx, "DELETE FROM feed_searches WHERE id=?", id)
	return repositories.Changed(result, err)
}

func Exists(ctx context.Context, database *sql.DB, id string) (bool, error) {
	return repositories.Exists(ctx, database, "SELECT EXISTS(SELECT 1 FROM feed_searches WHERE id=?)", id)
}

func Threads(ctx context.Context, database *sql.DB, searchID string) ([]DiscoveredThread, error) {
	return repositories.Collect(ctx, database,
		"SELECT id, title, canonical_url, month, first_seen_at, last_seen_at FROM discovered_threads WHERE search_id=? ORDER BY month, last_seen_at DESC, title", []any{searchID},
		func(rows *sql.Rows) (DiscoveredThread, error) {
			var value DiscoveredThread
			err := rows.Scan(&value.ID, &value.Title, &value.CanonicalURL, &value.Month, &value.FirstSeenAt, &value.LastSeenAt)
			return value, err
		})
}

func ManualURLs(ctx context.Context, database *sql.DB, searchID string) ([]ManualURL, error) {
	return repositories.Collect(ctx, database,
		"SELECT month, url FROM manual_search_month_urls WHERE search_id=?", []any{searchID},
		func(rows *sql.Rows) (ManualURL, error) {
			var value ManualURL
			err := rows.Scan(&value.Month, &value.URL)
			return value, err
		})
}

func SetManualURL(ctx context.Context, database *sql.DB, searchID string, month int64, url string) (int64, error) {
	result, err := database.ExecContext(ctx,
		"INSERT INTO manual_search_month_urls (search_id, month, url) VALUES (?, ?, ?) ON CONFLICT(search_id, month) DO UPDATE SET url=excluded.url, updated_at=CURRENT_TIMESTAMP", searchID, month, url)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func RemoveManualURL(ctx context.Context, database *sql.DB, searchID string, month int64) (bool, error) {
	result, err := database.ExecContext(ctx, "DELETE FROM manual_search_month_urls WHERE search_id=? AND month=?", searchID, month)
	return repositories.Changed(result, err)
}

func DueIDs(ctx context.Context, database *sql.DB) ([]string, error) {
	return repositories.Collect(ctx, database,
		"SELECT s.id FROM feed_searches s JOIN feeds f ON f.id=s.feed_id WHERE f.active=1 AND length(trim(s.term))>0 AND s.year BETWEEN 1 AND 9999 ORDER BY s.created_at, s.id", nil,
		func(rows *sql.Rows) (string, error) { var id string; err := rows.Scan(&id); return id, err })
}

func GetTarget(ctx context.Context, database *sql.DB, searchID string) (*Target, error) {
	var value Target
	err := database.QueryRowContext(ctx,
		"SELECT s.term, s.feed_id, s.year FROM feed_searches s JOIN feeds f ON f.id=s.feed_id WHERE s.id=?", searchID,
	).Scan(&value.Term, &value.FeedID, &value.Year)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func PersistDiscovery(ctx context.Context, database *sql.DB, searchID string, threads []DiscoveredThreadInput, now string) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, thread := range threads {
		id, err := repositories.NewID()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO discovered_threads (id, search_id, title, canonical_url, month, first_seen_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(search_id, canonical_url) DO UPDATE SET title=excluded.title, month=excluded.month, last_seen_at=excluded.last_seen_at",
			id, searchID, thread.Title, thread.CanonicalURL, thread.Month, now, now,
		); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE feed_searches SET last_attempt_at=?, last_result='success', last_error=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?", now, searchID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func RecordFailure(ctx context.Context, database *sql.DB, searchID, now, message string) error {
	_, err := database.ExecContext(ctx,
		"UPDATE feed_searches SET last_attempt_at=?, last_result='failure', last_error=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", now, message, searchID)
	return err
}
