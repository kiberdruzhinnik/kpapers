// Package feeds implements repository operations for feeds.
package feeds

import (
	"context"
	"database/sql"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
)

type Feed struct {
	ID                     string `json:"id"`
	DisplayName            string `json:"display_name"`
	Description            string `json:"description"`
	Active                 bool   `json:"active"`
	RefreshIntervalSeconds *int64 `json:"refresh_interval_seconds"`
}

type ProxyConfig struct {
	Mode string
	URL  *string
}

func List(ctx context.Context, database *sql.DB) ([]Feed, error) {
	return repositories.Collect(ctx, database,
		"SELECT id, display_name, description, active, refresh_interval_seconds FROM feeds ORDER BY display_name", nil,
		func(rows *sql.Rows) (Feed, error) {
			var feed Feed
			err := rows.Scan(&feed.ID, &feed.DisplayName, &feed.Description, &feed.Active, &feed.RefreshIntervalSeconds)
			return feed, err
		})
}

func Get(ctx context.Context, database *sql.DB, id string) (*Feed, error) {
	var feed Feed
	err := database.QueryRowContext(ctx,
		"SELECT id, display_name, description, active, refresh_interval_seconds FROM feeds WHERE id = ?", id,
	).Scan(&feed.ID, &feed.DisplayName, &feed.Description, &feed.Active, &feed.RefreshIntervalSeconds)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &feed, nil
}

func Create(ctx context.Context, database *sql.DB, id, displayName, description string, refreshIntervalSeconds *int64) (Feed, error) {
	if _, err := database.ExecContext(ctx,
		"INSERT INTO feeds (id, slug, display_name, description, refresh_interval_seconds) VALUES (?, ?, ?, ?, ?)",
		id, id, displayName, description, refreshIntervalSeconds,
	); err != nil {
		return Feed{}, err
	}
	feed, err := Get(ctx, database, id)
	if err != nil {
		return Feed{}, err
	}
	if feed == nil {
		return Feed{}, sql.ErrNoRows
	}
	return *feed, nil
}

func Update(ctx context.Context, database *sql.DB, id, displayName, description string, refreshIntervalSeconds *int64) (*Feed, error) {
	result, err := database.ExecContext(ctx,
		"UPDATE feeds SET display_name = ?, description = ?, refresh_interval_seconds = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND active = 1",
		displayName, description, refreshIntervalSeconds, id,
	)
	changed, err := repositories.Changed(result, err)
	if err != nil || !changed {
		return nil, err
	}
	return Get(ctx, database, id)
}

func Deactivate(ctx context.Context, database *sql.DB, id string) (bool, error) {
	result, err := database.ExecContext(ctx,
		"UPDATE feeds SET active = 0, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND active = 1", id,
	)
	return repositories.Changed(result, err)
}

func SetActive(ctx context.Context, database *sql.DB, id string, active bool) (bool, error) {
	result, err := database.ExecContext(ctx,
		"UPDATE feeds SET active=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", active, id,
	)
	return repositories.Changed(result, err)
}

func Delete(ctx context.Context, database *sql.DB, id string) (bool, error) {
	result, err := database.ExecContext(ctx, "DELETE FROM feeds WHERE id=?", id)
	return repositories.Changed(result, err)
}

func ExistsActive(ctx context.Context, database *sql.DB, id string) (bool, error) {
	return repositories.Exists(ctx, database, "SELECT EXISTS(SELECT 1 FROM feeds WHERE id=? AND active=1)", id)
}

func Exists(ctx context.Context, database *sql.DB, id string) (bool, error) {
	return repositories.Exists(ctx, database, "SELECT EXISTS(SELECT 1 FROM feeds WHERE id=?)", id)
}

func ActiveStatus(ctx context.Context, database *sql.DB, id string) (*bool, error) {
	var active sql.NullInt64
	if err := database.QueryRowContext(ctx, "SELECT active FROM feeds WHERE id=?", id).Scan(&active); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	value := active.Int64 != 0
	return &value, nil
}

func ActiveDisplayName(ctx context.Context, database *sql.DB, id string) (*string, error) {
	var value string
	if err := database.QueryRowContext(ctx, "SELECT display_name FROM feeds WHERE id = ? AND active = 1", id).Scan(&value); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &value, nil
}

func GetProxyConfig(ctx context.Context, database *sql.DB, id string) (*ProxyConfig, error) {
	var config ProxyConfig
	var url sql.NullString
	if err := database.QueryRowContext(ctx, "SELECT proxy_mode, proxy_url FROM feeds WHERE id=?", id).Scan(&config.Mode, &url); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if url.Valid {
		config.URL = &url.String
	}
	return &config, nil
}

func SetProxy(ctx context.Context, database *sql.DB, id, mode string, proxyURL *string) (bool, error) {
	result, err := database.ExecContext(ctx,
		"UPDATE feeds SET proxy_mode=?, proxy_url=?, updated_at=CURRENT_TIMESTAMP WHERE id=?", mode, proxyURL, id,
	)
	return repositories.Changed(result, err)
}
