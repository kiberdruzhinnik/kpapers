// Package support contains regression helpers shared by Go integration tests.
package support

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

const (
	goldenContextLines = 2
	goldenMaxLineChars = 160
)

func GoldenPath(name string) string {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot locate golden support source file")
	}
	return filepath.Join(filepath.Dir(source), "..", "fixtures", "golden", filepath.FromSlash(name))
}

func AssertGolden(name string, actual []byte) error {
	path := GoldenPath(name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("create golden directory: %w", err)
		}
		if err := os.WriteFile(path, actual, 0o644); err != nil {
			return fmt.Errorf("write golden file: %w", err)
		}
		return nil
	}
	return CheckGolden(path, actual)
}

func CheckGolden(path string, actual []byte) error {
	expected, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("missing golden file %s (%v); run with UPDATE_GOLDEN=1 to create it", path, err)
	}
	if bytes.Equal(expected, actual) {
		return nil
	}
	return fmt.Errorf("golden mismatch for %s\n%s\nrun with UPDATE_GOLDEN=1 to accept an intentional change", path, DiffReport(expected, actual))
}

func DiffReport(expected, actual []byte) string {
	if bytes.Equal(expected, actual) {
		return ""
	}
	if !isUTF8(expected) || !isUTF8(actual) {
		return byteDiff(expected, actual)
	}
	return lineDiff(string(expected), string(actual))
}

func isUTF8(value []byte) bool {
	return utf8.Valid(value)
}

func lineDiff(expected, actual string) string {
	expectedLines := strings.Split(expected, "\n")
	actualLines := strings.Split(actual, "\n")
	first := 0
	for first < len(expectedLines) && first < len(actualLines) && expectedLines[first] == actualLines[first] {
		first++
	}
	var report strings.Builder
	fmt.Fprintf(&report, "first difference at line %d (expected %d lines, actual %d lines)\n", first+1, len(expectedLines), len(actualLines))
	start := max(0, first-goldenContextLines)
	end := min(max(len(expectedLines), len(actualLines)), first+goldenContextLines+1)
	for index := start; index < end; index++ {
		if index < len(expectedLines) && index < len(actualLines) && expectedLines[index] == actualLines[index] {
			fmt.Fprintf(&report, "  %6d  %s\n", index+1, clipLine(expectedLines[index]))
			continue
		}
		if index < len(expectedLines) {
			fmt.Fprintf(&report, "- %6d  %s\n", index+1, clipLine(expectedLines[index]))
		}
		if index < len(actualLines) {
			fmt.Fprintf(&report, "+ %6d  %s\n", index+1, clipLine(actualLines[index]))
		}
	}
	return strings.TrimRight(report.String(), "\n")
}

func clipLine(line string) string {
	runes := []rune(line)
	if len(runes) <= goldenMaxLineChars {
		return line
	}
	return string(runes[:goldenMaxLineChars]) + "…"
}

func byteDiff(expected, actual []byte) string {
	first := 0
	for first < len(expected) && first < len(actual) && expected[first] == actual[first] {
		first++
	}
	return fmt.Sprintf("binary content differs at byte offset %d (expected %d bytes, actual %d bytes)", first, len(expected), len(actual))
}
