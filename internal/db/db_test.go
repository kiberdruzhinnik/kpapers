package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSQLiteDSNTranslatesAndPreservesQueryOptions(t *testing.T) {
	for _, tc := range []struct {
		input string
		base  string
		mode  string
	}{
		{"sqlite:///data/kpapers.sqlite?mode=rwc", "file:/data/kpapers.sqlite", "rwc"},
		{"sqlite://kpapers.db?cache=shared", "file:kpapers.db", "rwc"},
		{"file:relative.db?mode=ro", "file:relative.db", "ro"},
	} {
		got, err := SQLiteDSN(tc.input)
		if err != nil {
			t.Fatalf("SQLiteDSN(%q): %v", tc.input, err)
		}
		base, rawQuery, ok := strings.Cut(got, "?")
		if !ok || base != tc.base {
			t.Errorf("SQLiteDSN(%q) base = %q", tc.input, base)
			continue
		}
		query, err := url.ParseQuery(rawQuery)
		if err != nil {
			t.Fatal(err)
		}
		if query.Get("mode") != tc.mode {
			t.Errorf("SQLiteDSN(%q) mode = %q, want %q", tc.input, query.Get("mode"), tc.mode)
		}
		pragmas := query["_pragma"]
		if !contains(pragmas, busyTimeoutPragma) ||
			!contains(pragmas, foreignKeysPragma) ||
			!contains(pragmas, tempStorePragma) {
			t.Errorf("SQLiteDSN(%q) pragmas = %#v", tc.input, pragmas)
		}
		if len(pragmas) != 3 {
			t.Errorf("SQLiteDSN(%q) repeated a required pragma: %#v", tc.input, pragmas)
		}
	}
}

func TestSQLiteDSNReplacesConflictingPragmasAndMemoryDSNs(t *testing.T) {
	got, err := SQLiteDSN("sqlite:///tmp/db.sqlite?_pragma=busy_timeout(100)&_pragma=journal_mode(WAL)&_pragma=temp_store(2)&_busy_timeout=10")
	if err != nil {
		t.Fatal(err)
	}
	_, rawQuery, _ := strings.Cut(got, "?")
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		t.Fatal(err)
	}
	if query.Get("_busy_timeout") != "" ||
		len(query["_pragma"]) != 4 ||
		!contains(query["_pragma"], "journal_mode(WAL)") ||
		!contains(query["_pragma"], tempStorePragma) ||
		contains(query["_pragma"], "temp_store(2)") {
		t.Fatalf("merged pragmas = %#v", query)
	}
	for _, input := range []string{":memory:", "sqlite::memory:"} {
		dsn, err := SQLiteDSN(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(dsn, "file::memory:") {
			t.Errorf("SQLiteDSN(%q) = %q", input, dsn)
		}
		_, queryText, _ := strings.Cut(dsn, "?")
		params, err := url.ParseQuery(queryText)
		if err != nil || params.Get("cache") != "shared" {
			t.Errorf("memory DSN %q params = %#v, err=%v", input, params, err)
		}
	}
}

func TestSQLiteDSNRejectsUnsupportedAndMalformedURLs(t *testing.T) {
	for _, input := range []string{"", "postgres://db", "sqlite:///db?bad=%zz", "sqlite:///db#fragment"} {
		if _, err := SQLiteDSN(input); err == nil {
			t.Errorf("SQLiteDSN(%q) unexpectedly succeeded", input)
		}
	}
}

func TestOpenMemoryDatabaseUsesSingleConnectionAndPragmas(t *testing.T) {
	database, err := Open("sqlite::memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if got := database.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("memory MaxOpenConnections = %d, want 1", got)
	}
	assertPragma(t, database, "busy_timeout", 5000)
	assertPragma(t, database, "foreign_keys", 1)
	assertPragma(t, database, "temp_store", 1)
	if _, err := database.ExecContext(context.Background(), "CREATE TABLE sample (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentReadWriteDoesNotReturnDatabaseLocked(t *testing.T) {
	database, err := Open("sqlite://" + filepath.Join(t.TempDir(), "concurrent.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if got := database.Stats().MaxOpenConnections; got != defaultMaxOpenConnections {
		t.Fatalf("file MaxOpenConnections = %d, want %d", got, defaultMaxOpenConnections)
	}
	if _, err := database.Exec("CREATE TABLE entries (id INTEGER PRIMARY KEY, value TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	errs := make(chan error, 2)
	wait.Add(2)
	go func() {
		defer wait.Done()
		for i := 0; i < 80; i++ {
			if _, err := database.Exec("INSERT INTO entries(value) VALUES (?)", fmt.Sprintf("row-%d", i)); err != nil {
				errs <- err
				return
			}
		}
	}()
	go func() {
		defer wait.Done()
		for i := 0; i < 80; i++ {
			var count int
			if err := database.QueryRow("SELECT COUNT(*) FROM entries").Scan(&count); err != nil {
				errs <- err
				return
			}
		}
	}()
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent read/write failed: %v", err)
	}
	assertPragma(t, database, "busy_timeout", 5000)
	assertPragma(t, database, "foreign_keys", 1)
	assertPragma(t, database, "temp_store", 1)
}

func assertPragma(t *testing.T, database *sql.DB, name string, want int) {
	t.Helper()
	var got int
	if err := database.QueryRow("PRAGMA " + name).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("PRAGMA %s = %d, want %d", name, got, want)
	}
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
