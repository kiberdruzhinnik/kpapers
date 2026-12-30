package db

import (
	"context"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kiberdruzhinnik/kpapers/migrations"
)

func TestMigrateAppliesAllEmbeddedVersionsAndIsIdempotent(t *testing.T) {
	database, err := Open("sqlite://" + filepath.Join(t.TempDir(), "fresh.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := context.Background()
	if err := Migrate(ctx, database); err != nil {
		t.Fatal(err)
	}
	assertMigrationRows(t, database, 8)
	if err := Migrate(ctx, database); err != nil {
		t.Fatal(err)
	}
	assertMigrationRows(t, database, 8)
	var violations int
	if err := database.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&violations); err != nil {
		t.Fatal(err)
	}
	if violations != 0 {
		t.Fatalf("foreign key violations = %d", violations)
	}
}

func TestMigrateTreatsRustSqlxDatabaseAsNoOpAndPreservesRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rust-migrated.sqlite")
	copyFile(t, filepath.Join("..", "..", "testdata", "baseline", "rust-migrated.sqlite"), path)
	database, err := Open("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var beforeFeeds int
	if err := database.QueryRow("SELECT COUNT(*) FROM feeds").Scan(&beforeFeeds); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), database); err != nil {
		t.Fatal(err)
	}
	var afterFeeds int
	if err := database.QueryRow("SELECT COUNT(*) FROM feeds").Scan(&afterFeeds); err != nil {
		t.Fatal(err)
	}
	if beforeFeeds != afterFeeds {
		t.Fatalf("Rust feed rows changed from %d to %d", beforeFeeds, afterFeeds)
	}
	assertMigrationRows(t, database, 8)
}

func TestMigrateRejectsChecksumMismatchAndDirtyMigration(t *testing.T) {
	database, err := Open("sqlite://" + filepath.Join(t.TempDir(), "checksum.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := Migrate(context.Background(), database); err != nil {
		t.Fatal(err)
	}
	badSource := fstest.MapFS{
		"0001_initial.sql": &fstest.MapFile{Data: []byte("CREATE TABLE changed (id INTEGER)")},
	}
	if err := MigrateFS(context.Background(), database, badSource); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("checksum mismatch error = %v", err)
	}
	if _, err := database.Exec("INSERT INTO _sqlx_migrations(version, description, success, checksum, execution_time) VALUES (99, 'dirty', FALSE, X'', 0)"); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), database); err == nil || !strings.Contains(err.Error(), "dirty migration 99") {
		t.Fatalf("dirty migration error = %v", err)
	}
}

func TestMigrateRollsBackFailingMigration(t *testing.T) {
	database, err := Open("sqlite://" + filepath.Join(t.TempDir(), "failing.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	source := fstest.MapFS{
		"0001_first.sql":  &fstest.MapFile{Data: []byte("CREATE TABLE first_table (id INTEGER);")},
		"0002_second.sql": &fstest.MapFile{Data: []byte("CREATE TABLE broken (")},
	}
	if err := MigrateFS(context.Background(), database, source); err == nil {
		t.Fatal("invalid migration unexpectedly succeeded")
	}
	var firstTableExists int
	if err := database.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='first_table'").Scan(&firstTableExists); err != nil {
		t.Fatal(err)
	}
	if firstTableExists != 1 {
		t.Fatal("earlier successful migration did not commit")
	}
	var recorded int
	if err := database.QueryRow("SELECT COUNT(*) FROM _sqlx_migrations WHERE version=2").Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != 0 {
		t.Fatal("failed migration was recorded as applied")
	}
}

func assertMigrationRows(t *testing.T, database *sql.DB, expected int) {
	t.Helper()
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM _sqlx_migrations").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != expected {
		t.Fatalf("migration count = %d, want %d", count, expected)
	}
	rows, err := database.Query("SELECT version, description, success, checksum FROM _sqlx_migrations ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var version int64
		var description string
		var success bool
		var checksum []byte
		if err := rows.Scan(&version, &description, &success, &checksum); err != nil {
			t.Fatal(err)
		}
		if !success || len(checksum) != 48 {
			t.Fatalf("migration %d success=%t checksum length=%d", version, success, len(checksum))
		}
		name := migrationName(t, version)
		expectedDescription := strings.ReplaceAll(strings.TrimSuffix(strings.SplitN(name, "_", 2)[1], ".sql"), "_", " ")
		if description != expectedDescription {
			t.Fatalf("migration %d description = %q, want %q", version, description, expectedDescription)
		}
		body, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		wantChecksum := sha512.Sum384(body)
		if hex.EncodeToString(checksum) != hex.EncodeToString(wantChecksum[:]) {
			t.Fatalf("migration %d checksum mismatch", version)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func migrationName(t *testing.T, version int64) string {
	t.Helper()
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), fmt.Sprintf("%04d_", version)) {
			return entry.Name()
		}
	}
	t.Fatalf("migration %d not found", version)
	return ""
}

func copyFile(t *testing.T, source, destination string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, data, 0600); err != nil {
		t.Fatal(err)
	}
}
