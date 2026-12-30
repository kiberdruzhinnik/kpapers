package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

func TestParseArgsAndInputClassification(t *testing.T) {
	args, help, err := parseArgs([]string{"https://disk.yandex.ru/d/token", "out"})
	if err != nil || help || args == nil || args.source != "https://disk.yandex.ru/d/token" || args.output != "out" {
		t.Fatalf("parseArgs() = %#v, help=%t, err=%v", args, help, err)
	}
	for _, value := range [][]string{{}, {"source"}, {"source", "out", "extra"}} {
		if _, help, err := parseArgs(value); err == nil || help {
			t.Errorf("parseArgs(%q) = help=%t, err=%v", value, help, err)
		}
	}
	for _, value := range [][]string{{"--help"}, {"-h"}} {
		if args, help, err := parseArgs(value); err != nil || !help || args != nil {
			t.Errorf("parseArgs(%q) = %#v, help=%t, err=%v", value, args, help, err)
		}
	}
	for _, source := range []string{"https://disk.yandex.ru/d/token", "http://example.test/a.pdf", "fixture:folder"} {
		if classifyInput(source) != providerInput {
			t.Errorf("%q was not classified as provider input", source)
		}
	}
	for _, source := range []string{"article.pdf", "./article.pdf", "/tmp/a://b.pdf", "folder/a.pdf"} {
		if classifyInput(source) != localInput {
			t.Errorf("%q was not classified as local input", source)
		}
	}
}

func TestUsageDocumentsProviderAndOutputForms(t *testing.T) {
	for _, value := range []string{
		"Usage: kpapers-extract <SOURCE> <OUTPUT>",
		"https://cloud.mail.ru/public/<owner>/<token>",
		"https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf>",
		"https://disk.yandex.ru/d/<token>",
		"?path=/.../<filename.pdf>",
		"/path/to/article.pdf",
		"folder links",
		"exact Markdown file path",
	} {
		if !strings.Contains(usage, value) {
			t.Errorf("usage does not contain %q", value)
		}
	}
}

func TestConfiguredProxyAndLocalSourceIsolation(t *testing.T) {
	if _, err := configuredProxy(config.FromLookup(func(name string) (string, bool) {
		if name == "KPAPERS_PROXY_URL" {
			return "not a proxy URL", true
		}
		return "", false
	}).ProxyURL); err == nil {
		t.Fatal("malformed provider proxy was accepted")
	}
	if err := proxy.ValidateSetting(config.FromLookup(func(name string) (string, bool) {
		if name == "KPAPERS_PROXY_URL" {
			return "not a proxy URL", true
		}
		return "", false
	}).ProxyURL); err == nil {
		t.Fatal("proxy validator accepted malformed provider proxy")
	}
}

func TestReadLocalPDFValidatesFileTypeAndMaximumSize(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "folder.pdf"), 0o755); err != nil {
		t.Fatal(err)
	}
	textFile := filepath.Join(directory, "notes.txt")
	if err := os.WriteFile(textFile, []byte("%PDF-1"), 0o644); err != nil {
		t.Fatal(err)
	}
	largeFile := filepath.Join(directory, "large.pdf")
	if err := os.WriteFile(largeFile, []byte("%PDF-0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	smallFile := filepath.Join(directory, "small.PDF")
	if err := os.WriteFile(smallFile, []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readLocalPDF(filepath.Join(directory, "missing.pdf"), 1024); err == nil || !strings.Contains(err.Error(), "could not read local PDF") {
		t.Errorf("missing path error = %v", err)
	}
	if _, _, err := readLocalPDF(filepath.Join(directory, "folder.pdf"), 1024); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("directory error = %v", err)
	}
	if _, _, err := readLocalPDF(textFile, 1024); err == nil || !strings.Contains(err.Error(), ".pdf extension") {
		t.Errorf("extension error = %v", err)
	}
	if _, _, err := readLocalPDF(largeFile, 8); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Errorf("size error = %v", err)
	}
	filename, content, err := readLocalPDF(smallFile, 4)
	if err != nil || filename != "small.PDF" || string(content) != "%PDF" {
		t.Fatalf("readLocalPDF() = %q %q %v", filename, content, err)
	}
}

func TestSingleOutputWritesAtomicallyAndPreservesExistingOnExtractionFailure(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "nested", "article.md")
	result := processSinglePDFWith("source.pdf", output, 1024, func() ([]byte, error) {
		return []byte("pdf bytes"), nil
	}, func(string, []byte, uint64) (string, error) {
		return "new markdown\n", nil
	})
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.outputName != output {
		t.Fatalf("output name = %q", result.outputName)
	}
	if value, err := os.ReadFile(output); err != nil || string(value) != "new markdown\n" {
		t.Fatalf("written output = %q, err=%v", value, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(output)); err != nil || len(entries) != 1 {
		t.Fatalf("temporary output residue: entries=%v err=%v", entries, err)
	}
	if err := os.WriteFile(output, []byte("keep old output"), 0o644); err != nil {
		t.Fatal(err)
	}
	failed := processSinglePDFWith("source.pdf", output, 1024, func() ([]byte, error) {
		return []byte("pdf bytes"), nil
	}, func(string, []byte, uint64) (string, error) {
		return "", errors.New("bad PDF")
	})
	if failed.err == nil {
		t.Fatal("invalid extraction unexpectedly succeeded")
	}
	if value, err := os.ReadFile(output); err != nil || string(value) != "keep old output" {
		t.Fatalf("failed extraction changed existing output: %q, err=%v", value, err)
	}
}

func TestFolderOutputNamesAreSafeDeterministicAndCollisionResistant(t *testing.T) {
	files := []remotePDF{
		{Filename: "../Study.pdf", ProviderID: "provider-a", Path: "/a"},
		{Filename: `..\study.pdf`, ProviderID: "provider-b", Path: "/b"},
		{Filename: "...pdf", ProviderID: "provider-c", Path: "/c"},
	}
	first := outputNames(files)
	second := outputNames(files)
	if len(first) != 3 || strings.Join(first, "|") != strings.Join(second, "|") || first[0] == first[1] {
		t.Fatalf("output names are not deterministic and unique: %v / %v", first, second)
	}
	seen := make(map[string]bool)
	for _, name := range first {
		if filepath.Base(name) != name || strings.HasPrefix(name, ".") || seen[strings.ToLower(name)] {
			t.Errorf("unsafe or duplicate output name %q", name)
		}
		seen[strings.ToLower(name)] = true
	}
}

func TestSafeErrorSummaryRedactsURLAndCapsLength(t *testing.T) {
	if got := safeErrorText("failed at https://host.test/path?secret=1 timeout"); got != "failed at [URL redacted] timeout" {
		t.Fatalf("redacted error = %q", got)
	}
	if got := safeErrorText(strings.Repeat("x", 501)); len([]rune(got)) != 500 {
		t.Fatalf("error length = %d", len([]rune(got)))
	}
}

func TestReportResultsUsesSummaryAndPerFileErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	failed := reportResults([]fileResult{{sourceName: "ok.pdf", outputName: "ok.md"}, {sourceName: "bad.pdf", err: errors.New("download failed")}}, &stdout, &stderr)
	if !failed || !strings.Contains(stdout.String(), "Wrote ok.pdf -> ok.md") || !strings.Contains(stdout.String(), "Processed 2 PDF files; 1 succeeded, 1 failed.") || stderr.String() != "Failed bad.pdf: download failed\n" {
		t.Fatalf("report failed=%t stdout=%q stderr=%q", failed, stdout.String(), stderr.String())
	}
}
