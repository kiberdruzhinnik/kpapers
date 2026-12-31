package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

const defaultMaxOpenConnections = 5

// Open opens a SQLite database with the verified pragma settings. In-memory
// databases use one connection so each operation sees the same database.
func Open(databaseURL string) (*sql.DB, error) {
	dsn, err := SQLiteDSN(databaseURL)
	if err != nil {
		return nil, err
	}
	database, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	maxConnections := defaultMaxOpenConnections
	if isMemoryDSN(dsn) {
		maxConnections = 1
	}
	database.SetMaxOpenConns(maxConnections)
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("connect to SQLite database: %w", err)
	}
	return database, nil
}
