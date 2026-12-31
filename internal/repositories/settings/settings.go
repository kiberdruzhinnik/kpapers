// Package settings implements application setting queries.
package settings

import (
	"context"
	"database/sql"
)

func Get(ctx context.Context, database *sql.DB, key string) (*string, error) {
	var value string
	if err := database.QueryRowContext(ctx, "SELECT value FROM application_settings WHERE key=?", key).Scan(&value); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &value, nil
}

func Set(ctx context.Context, database *sql.DB, key, value string) error {
	_, err := database.ExecContext(ctx,
		"INSERT INTO application_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP",
		key, value,
	)
	return err
}

func Delete(ctx context.Context, database *sql.DB, key string) error {
	_, err := database.ExecContext(ctx, "DELETE FROM application_settings WHERE key=?", key)
	return err
}
