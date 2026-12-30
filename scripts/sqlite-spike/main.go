package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	busyTimeoutMS = 5000
	spillRows     = 4096
	spillBytes    = 4096
)

func main() {
	if len(os.Args) < 2 {
		fail("usage: sqlite-spike pragma|busy <dir>|temp <label> <expected-dir> <other-dir>|missing-temp")
	}

	var err error
	switch os.Args[1] {
	case "pragma":
		err = runPragmaProbes()
	case "busy":
		if len(os.Args) != 3 {
			fail("busy mode requires a writable database directory")
		}
		err = runBusyProbes(os.Args[2])
	case "temp":
		if len(os.Args) != 5 {
			fail("temp mode requires a label, expected temp directory, and other temp directory")
		}
		err = runTempProbe(os.Args[2], os.Args[3], os.Args[4])
	case "missing-temp":
		err = runMissingTempProbe()
	default:
		fail("unknown mode: " + os.Args[1])
	}
	if err != nil {
		fail(err.Error())
	}
}

func runPragmaProbes() error {
	probes := []struct {
		name  string
		query string
	}{
		{name: "_pragma", query: "_pragma=busy_timeout(5000)"},
		{name: "_busy_timeout", query: "_busy_timeout=5000"},
	}
	for i, probe := range probes {
		dsn := fmt.Sprintf("file:pragma-probe-%d?mode=memory&cache=shared&%s", i, probe.query)
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return fmt.Errorf("open %s probe: %w", probe.name, err)
		}
		var value int
		err = db.QueryRowContext(context.Background(), "PRAGMA busy_timeout").Scan(&value)
		closeErr := db.Close()
		if err != nil {
			return fmt.Errorf("read busy_timeout for %s probe: %w", probe.name, err)
		}
		if closeErr != nil {
			return fmt.Errorf("close %s probe: %w", probe.name, closeErr)
		}
		if probe.name == "_pragma" && value != busyTimeoutMS {
			return fmt.Errorf("%s set busy_timeout to %d ms, want %d ms", probe.name, value, busyTimeoutMS)
		}
		fmt.Printf("pragma_syntax=%s busy_timeout_ms=%d\n", probe.name, value)
	}
	return nil
}

func runBusyProbes(dir string) error {
	probes := []struct {
		name  string
		query string
	}{{name: "_pragma", query: "_pragma=busy_timeout(5000)"}}
	for _, probe := range probes {
		path := filepath.Join(dir, "sqlite-lock-"+strings.TrimPrefix(probe.name, "_")+".db")
		_ = os.Remove(path)
		dsn := "file:" + path + "?mode=rwc&" + probe.query
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return fmt.Errorf("open %s concurrency probe: %w", probe.name, err)
		}
		db.SetMaxOpenConns(4)
		if _, err = db.ExecContext(context.Background(), "CREATE TABLE lock_probe (id INTEGER PRIMARY KEY, label TEXT NOT NULL)"); err != nil {
			_ = db.Close()
			return fmt.Errorf("create table for %s concurrency probe: %w", probe.name, err)
		}
		var timeout int
		if err = db.QueryRowContext(context.Background(), "PRAGMA busy_timeout").Scan(&timeout); err != nil {
			_ = db.Close()
			return fmt.Errorf("read busy_timeout for %s concurrency probe: %w", probe.name, err)
		}
		if timeout != busyTimeoutMS {
			_ = db.Close()
			return fmt.Errorf("%s set busy_timeout to %d ms, want %d ms", probe.name, timeout, busyTimeoutMS)
		}

		tx, err := db.BeginTx(context.Background(), nil)
		if err != nil {
			_ = db.Close()
			return fmt.Errorf("begin writer transaction for %s: %w", probe.name, err)
		}
		if _, err = tx.ExecContext(context.Background(), "INSERT INTO lock_probe(label) VALUES ('first writer')"); err != nil {
			_ = tx.Rollback()
			_ = db.Close()
			return fmt.Errorf("lock database for %s: %w", probe.name, err)
		}

		started := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			close(started)
			_, execErr := db.ExecContext(context.Background(), "INSERT INTO lock_probe(label) VALUES ('second writer')")
			result <- execErr
		}()
		<-started
		time.Sleep(250 * time.Millisecond)
		if err = tx.Commit(); err != nil {
			_ = db.Close()
			return fmt.Errorf("commit first writer for %s: %w", probe.name, err)
		}
		if err = <-result; err != nil {
			_ = db.Close()
			return fmt.Errorf("concurrent insert for %s failed: %w", probe.name, err)
		}
		var rows int
		if err = db.QueryRowContext(context.Background(), "SELECT count(*) FROM lock_probe").Scan(&rows); err != nil {
			_ = db.Close()
			return fmt.Errorf("count rows for %s concurrency probe: %w", probe.name, err)
		}
		if rows != 2 {
			_ = db.Close()
			return fmt.Errorf("%s concurrency probe wrote %d rows, want 2", probe.name, rows)
		}
		if err = db.Close(); err != nil {
			return fmt.Errorf("close %s concurrency probe: %w", probe.name, err)
		}
		fmt.Printf("concurrency_syntax=%s busy_timeout_ms=%d rows=%d result=ok\n", probe.name, timeout, rows)
	}
	return nil
}

func runTempProbe(label, expectedDir, otherDir string) error {
	db, err := sql.Open("sqlite", "file::memory:?cache=shared")
	if err != nil {
		return fmt.Errorf("open in-memory temp probe: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		return fmt.Errorf("reserve temp probe connection: %w", err)
	}
	defer conn.Close()
	beforeExpected, err := directoryFileSizes(expectedDir)
	if err != nil {
		return err
	}
	beforeOther, err := directoryFileSizes(otherDir)
	if err != nil {
		return err
	}
	beforeDefault, err := directoryFileSizes("/tmp")
	if err != nil {
		return err
	}
	if _, err = conn.ExecContext(context.Background(), "PRAGMA temp_store=FILE"); err != nil {
		return fmt.Errorf("set temp_store=FILE: %w", err)
	}
	if _, err = conn.ExecContext(context.Background(), "PRAGMA temp.cache_size=8"); err != nil {
		return fmt.Errorf("set temporary cache size: %w", err)
	}
	var tempStore int
	if err = conn.QueryRowContext(context.Background(), "PRAGMA temp_store").Scan(&tempStore); err != nil {
		return fmt.Errorf("read temp_store: %w", err)
	}
	if tempStore != 1 {
		return fmt.Errorf("temp_store is %d, want FILE (1)", tempStore)
	}
	if _, err = conn.ExecContext(context.Background(), "CREATE TEMP TABLE spill_probe (payload BLOB NOT NULL)"); err != nil {
		return fmt.Errorf("create temporary spill table: %w", err)
	}
	statement, err := conn.PrepareContext(context.Background(), "INSERT INTO spill_probe(payload) VALUES (?)")
	if err != nil {
		return fmt.Errorf("prepare temporary spill inserts: %w", err)
	}
	defer statement.Close()
	payload := make([]byte, spillBytes)
	for i := 0; i < spillRows; i++ {
		payload[0] = byte(i)
		if _, err = statement.ExecContext(context.Background(), payload); err != nil {
			return fmt.Errorf("insert temporary spill row %d: %w", i, err)
		}
	}
	var rows int
	if err = conn.QueryRowContext(context.Background(), "SELECT count(*) FROM spill_probe").Scan(&rows); err != nil {
		return fmt.Errorf("count temporary spill rows: %w", err)
	}
	expectedFiles, err := directoryFileSizes(expectedDir)
	if err != nil {
		return err
	}
	otherFiles, err := directoryFileSizes(otherDir)
	if err != nil {
		return err
	}
	defaultFiles, err := directoryFileSizes("/tmp")
	if err != nil {
		return err
	}
	expectedBytes := changedFileBytes(beforeExpected, expectedFiles)
	otherBytes := changedFileBytes(beforeOther, otherFiles)
	defaultBytes := changedFileBytes(beforeDefault, defaultFiles)
	observed := "not-visible"
	if expectedBytes > 0 {
		observed = label
	} else if otherBytes > 0 {
		observed = "alternate-configured-directory"
	} else if defaultBytes > 0 {
		observed = "default-tmp-directory"
	}
	fmt.Printf("temp_store=FILE rows=%d env_source=%s observed_directory=%s expected_dir_bytes=%d alternate_dir_bytes=%d default_tmp_bytes=%d SQLITE_TMPDIR=%q TMPDIR=%q\n", rows, label, observed, expectedBytes, otherBytes, defaultBytes, os.Getenv("SQLITE_TMPDIR"), os.Getenv("TMPDIR"))
	return nil
}

func runMissingTempProbe() error {
	db, err := sql.Open("sqlite", "file::memory:?cache=shared")
	if err != nil {
		return fmt.Errorf("open in-memory missing-temp probe: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		return fmt.Errorf("reserve missing-temp connection: %w", err)
	}
	defer conn.Close()
	if _, err = conn.ExecContext(context.Background(), "PRAGMA temp_store=FILE"); err != nil {
		return fmt.Errorf("set temp_store=FILE: %w", err)
	}
	if _, err = conn.ExecContext(context.Background(), "PRAGMA temp.cache_size=8"); err != nil {
		return fmt.Errorf("set temporary cache size: %w", err)
	}
	if _, err = conn.ExecContext(context.Background(), "CREATE TEMP TABLE spill_probe (payload BLOB NOT NULL)"); err != nil {
		return reportMissingTempFailure(err)
	}
	statement, err := conn.PrepareContext(context.Background(), "INSERT INTO spill_probe(payload) VALUES (?)")
	if err != nil {
		return reportMissingTempFailure(err)
	}
	defer statement.Close()
	payload := make([]byte, spillBytes)
	for i := 0; i < spillRows; i++ {
		payload[0] = byte(i)
		if _, err = statement.ExecContext(context.Background(), payload); err != nil {
			return reportMissingTempFailure(err)
		}
	}
	return fmt.Errorf("temporary spill unexpectedly succeeded with SQLITE_TMPDIR=%q TMPDIR=%q", os.Getenv("SQLITE_TMPDIR"), os.Getenv("TMPDIR"))
}

func reportMissingTempFailure(err error) error {
	message := strings.ToLower(err.Error())
	if !strings.Contains(message, "unable to open") &&
		!strings.Contains(message, "permission denied") &&
		!strings.Contains(message, "read-only file system") &&
		!strings.Contains(message, "disk i/o error") {
		return fmt.Errorf("temp spill failed for an unexpected reason: %w", err)
	}
	fmt.Printf("missing_temp=failed_as_expected error=%q\n", err)
	return nil
}

func directoryFileSizes(dir string) (map[string]int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read temp directory %s: %w", dir, err)
	}
	files := make(map[string]int64)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("stat temp file %s: %w", filepath.Join(dir, entry.Name()), err)
		}
		files[entry.Name()] = info.Size()
	}
	return files, nil
}

func changedFileBytes(before, after map[string]int64) int64 {
	var total int64
	for name, size := range after {
		previousSize, existed := before[name]
		if !existed || size != previousSize {
			total += size
		}
	}
	return total
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
