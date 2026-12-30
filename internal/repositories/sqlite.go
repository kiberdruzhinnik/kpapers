// Package repositories contains SQLite queries for application records.
package repositories

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
)

// Queryer is implemented by *sql.DB and *sql.Tx.
type Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// Collect scans every row returned by a query and propagates both scan and
// iteration errors.
func Collect[T any](ctx context.Context, database Queryer, query string, args []any, scan func(*sql.Rows) (T, error)) ([]T, error) {
	rows, err := database.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// Exists runs a SELECT EXISTS expression.
func Exists(ctx context.Context, database Queryer, query string, args ...any) (bool, error) {
	var value int64
	if err := database.QueryRowContext(ctx, query, args...).Scan(&value); err != nil {
		return false, err
	}
	return value != 0, nil
}

// Changed reports whether an UPDATE or DELETE affected any rows.
func Changed(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

// RequireAffected is useful when the caller needs to distinguish an update
// from an operation that did not find its target.
func RequireAffected(result sql.Result, err error, operation string) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%s affected no rows", operation)
	}
	return nil
}

// NewID returns a random RFC 4122 version 4 identifier without external
// dependencies.
func NewID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(id[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}
