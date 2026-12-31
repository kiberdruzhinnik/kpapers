package db

import (
	"bytes"
	"context"
	"crypto/sha512"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kiberdruzhinnik/kpapers/migrations"
)

const sqlxMigrationsDDL = `CREATE TABLE IF NOT EXISTS _sqlx_migrations (
    version BIGINT PRIMARY KEY,
    description TEXT NOT NULL,
    installed_on TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    success BOOLEAN NOT NULL,
    checksum BLOB NOT NULL,
    execution_time BIGINT NOT NULL
)`

type migration struct {
	version     int64
	description string
	sql         []byte
	checksum    []byte
}

// ConnectAndMigrate opens the database and applies any pending embedded
// migrations before returning it to API startup.
func ConnectAndMigrate(ctx context.Context, databaseURL string) (*sql.DB, error) {
	database, err := Open(databaseURL)
	if err != nil {
		return nil, err
	}
	if err := Migrate(ctx, database); err != nil {
		_ = database.Close()
		return nil, err
	}
	return database, nil
}

// Migrate applies the embedded migration files while preserving sqlx's
// _sqlx_migrations table format and SHA-384 checksums.
func Migrate(ctx context.Context, database *sql.DB) error {
	return MigrateFS(ctx, database, migrations.FS)
}

// MigrateFS is the migration runner with an injectable source for tests.
func MigrateFS(ctx context.Context, database *sql.DB, source fs.FS) error {
	loaded, err := loadMigrations(source)
	if err != nil {
		return err
	}
	if _, err := database.ExecContext(ctx, sqlxMigrationsDDL); err != nil {
		return fmt.Errorf("create sqlx migration table: %w", err)
	}
	applied, err := readAppliedMigrations(ctx, database)
	if err != nil {
		return err
	}
	byVersion := make(map[int64]migration, len(loaded))
	for _, item := range loaded {
		byVersion[item.version] = item
	}
	// Check source versions in order first. When a migration body changed and
	// later migrations are absent from an injected source, report the checksum
	// mismatch at the earliest common version instead of a map-order-dependent
	// missing migration error.
	for _, item := range loaded {
		if record, ok := applied[item.version]; ok && !bytes.Equal(record.checksum, item.checksum) {
			return fmt.Errorf("migration %d checksum does not match applied migration", item.version)
		}
	}
	appliedVersions := make([]int64, 0, len(applied))
	for version := range applied {
		appliedVersions = append(appliedVersions, version)
	}
	sort.Slice(appliedVersions, func(i, j int) bool { return appliedVersions[i] < appliedVersions[j] })
	for _, version := range appliedVersions {
		if _, ok := byVersion[version]; !ok {
			return fmt.Errorf("applied migration %d is missing from source", version)
		}
	}
	for _, item := range loaded {
		if _, ok := applied[item.version]; ok {
			continue
		}
		if err := applyMigration(ctx, database, item); err != nil {
			return err
		}
	}
	return nil
}

type appliedMigration struct {
	checksum []byte
}

func readAppliedMigrations(ctx context.Context, database *sql.DB) (map[int64]appliedMigration, error) {
	rows, err := database.QueryContext(ctx, "SELECT version, success, checksum FROM _sqlx_migrations ORDER BY version")
	if err != nil {
		return nil, fmt.Errorf("read sqlx migrations: %w", err)
	}
	defer rows.Close()
	applied := make(map[int64]appliedMigration)
	for rows.Next() {
		var version int64
		var success bool
		var checksum []byte
		if err := rows.Scan(&version, &success, &checksum); err != nil {
			return nil, fmt.Errorf("scan sqlx migration record: %w", err)
		}
		if !success {
			return nil, fmt.Errorf("database contains dirty migration %d", version)
		}
		applied[version] = appliedMigration{checksum: append([]byte(nil), checksum...)}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read sqlx migration records: %w", err)
	}
	return applied, nil
}

func applyMigration(ctx context.Context, database *sql.DB, item migration) error {
	conn, err := database.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection for migration %d: %w", item.version, err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("enable foreign keys for migration %d: %w", item.version, err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %d: %w", item.version, err)
	}
	started := time.Now()
	if _, err := tx.ExecContext(ctx, string(item.sql)); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("execute migration %d (%s): %w", item.version, item.description, err)
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO _sqlx_migrations (version, description, success, checksum, execution_time) VALUES (?, ?, TRUE, ?, ?)",
		item.version, item.description, item.checksum, time.Since(started).Nanoseconds(),
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("record migration %d (%s): %w", item.version, item.description, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %d (%s): %w", item.version, item.description, err)
	}
	return nil
}

func loadMigrations(source fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, fmt.Errorf("read migration source: %w", err)
	}
	loaded := make([]migration, 0, len(entries))
	seen := make(map[int64]struct{})
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		versionText, descriptionText, ok := strings.Cut(strings.TrimSuffix(entry.Name(), ".sql"), "_")
		if !ok || versionText == "" || descriptionText == "" {
			return nil, fmt.Errorf("migration filename %q must be VERSION_description.sql", entry.Name())
		}
		version, err := strconv.ParseInt(versionText, 10, 64)
		if err != nil || version < 1 {
			return nil, fmt.Errorf("migration filename %q has an invalid version", entry.Name())
		}
		if _, exists := seen[version]; exists {
			return nil, fmt.Errorf("migration version %d appears more than once", version)
		}
		seen[version] = struct{}{}
		body, err := fs.ReadFile(source, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}
		checksum := sha512.Sum384(body)
		loaded = append(loaded, migration{
			version:     version,
			description: strings.ReplaceAll(descriptionText, "_", " "),
			sql:         body,
			checksum:    checksum[:],
		})
	}
	if len(loaded) == 0 {
		return nil, errors.New("migration source contains no SQL migrations")
	}
	sort.Slice(loaded, func(i, j int) bool { return loaded[i].version < loaded[j].version })
	return loaded, nil
}
