package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	_ "golang.org/x/crypto/x509roots/fallback"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/pdf"
	"github.com/kiberdruzhinnik/kpapers/internal/providers"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

const usage = "Usage: kpapers-extract <SOURCE> <OUTPUT>\n" +
	"Sources:\n" +
	"  https://cloud.mail.ru/public/<owner>/<token>                Mail Cloud public folder\n" +
	"  https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf> Mail Cloud PDF file\n" +
	"  https://disk.yandex.ru/d/<token>                             Yandex Disk public folder or PDF file\n" +
	"  https://disk.yandex.ru/d/<token>?path=/.../<filename.pdf>    Yandex Disk PDF file in a public folder\n" +
	"  /path/to/article.pdf                                         Local PDF file\n" +
	"Output:\n" +
	"  For folder links, OUTPUT is a directory: one Markdown file is written per PDF.\n" +
	"  For provider PDF file links and local PDF files, OUTPUT is the exact Markdown file path.\n"

type cliArgs struct {
	source string
	output string
}

type inputKind uint8

const (
	providerInput inputKind = iota
	localInput
)

type fileResult struct {
	sourceName string
	outputName string
	err        error
}

type remotePDF = providers.RemotePDF

func main() {
	args, showHelp, err := parseArgs(os.Args[1:])
	if showHelp {
		fmt.Print(usage)
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "kpapers-extract: %s\n", err)
		os.Exit(1)
	}
	failed, err := run(context.Background(), *args, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "kpapers-extract: %s\n", safeErrorText(err.Error()))
		os.Exit(1)
	}
	if failed {
		os.Exit(1)
	}
}

func parseArgs(args []string) (*cliArgs, bool, error) {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		return nil, true, nil
	}
	if len(args) != 2 {
		return nil, false, fmt.Errorf("%s", usage)
	}
	return &cliArgs{source: args[0], output: args[1]}, false, nil
}

func classifyInput(source string) inputKind {
	if strings.HasPrefix(source, "fixture:") || hasURLScheme(source) {
		return providerInput
	}
	return localInput
}

func hasURLScheme(source string) bool {
	index := strings.Index(source, "://")
	if index <= 0 {
		return false
	}
	scheme := source[:index]
	for position, value := range scheme {
		if position == 0 {
			if !((value >= 'a' && value <= 'z') || (value >= 'A' && value <= 'Z')) {
				return false
			}
			continue
		}
		if !((value >= 'a' && value <= 'z') || (value >= 'A' && value <= 'Z') || (value >= '0' && value <= '9') || value == '+' || value == '-' || value == '.') {
			return false
		}
	}
	return true
}

func run(ctx context.Context, args cliArgs, stdout, stderr io.Writer) (bool, error) {
	runtime := config.FromEnv()
	if classifyInput(args.source) == localInput {
		return runLocalSource(args, runtime, stdout, stderr)
	}
	if err := proxy.ValidateSetting(runtime.ProxyURL); err != nil {
		return false, err
	}
	effective, err := configuredProxy(runtime.ProxyURL)
	if err != nil {
		return false, err
	}
	resolved, err := providers.ResolveExtractorSource(ctx, args.source, effective)
	if err != nil {
		return false, fmt.Errorf("source resolution failed: %s", safeErrorText(effective.RedactText(err.Error())))
	}
	switch resolved.Kind {
	case providers.FolderSource:
		return processFolderSource(ctx, resolved.Files, args.output, resolved.Provider, effective, runtime.MaxPDFBytes, stdout, stderr)
	case providers.SinglePDFSource:
		if len(resolved.Files) != 1 {
			return false, fmt.Errorf("single-PDF source did not resolve exactly one PDF file")
		}
		file := resolved.Files[0]
		result := processSinglePDF(file.Filename, args.output, runtime.MaxPDFBytes, func() ([]byte, error) {
			content, err := providers.DownloadExtractorPDF(ctx, resolved.Provider, file, runtime.MaxPDFBytes, effective)
			if err != nil {
				return nil, fmt.Errorf("%s", safeErrorText(effective.RedactText(err.Error())))
			}
			return content, nil
		})
		return reportResults([]fileResult{result}, stdout, stderr), nil
	default:
		return false, fmt.Errorf("provider source resolved with an unsupported kind")
	}
}

func runLocalSource(args cliArgs, runtime config.AppConfig, stdout, stderr io.Writer) (bool, error) {
	filename, content, err := readLocalPDF(args.source, runtime.MaxPDFBytes)
	if err != nil {
		return false, err
	}
	result := processSinglePDF(filename, args.output, runtime.MaxPDFBytes, func() ([]byte, error) { return content, nil })
	return reportResults([]fileResult{result}, stdout, stderr), nil
}

func readLocalPDF(path string, maximumBytes uint64) (string, []byte, error) {
	metadata, err := os.Stat(path)
	if err != nil {
		return "", nil, fmt.Errorf("could not read local PDF %s: %w", path, err)
	}
	if !metadata.Mode().IsRegular() {
		return "", nil, fmt.Errorf("local input path is not a regular file: %s", path)
	}
	filename := filepath.Base(path)
	if extension := filepath.Ext(filename); !strings.EqualFold(extension, ".pdf") {
		return "", nil, fmt.Errorf("local input file must have a .pdf extension: %s", path)
	}
	if uint64(metadata.Size()) > maximumBytes {
		return "", nil, localSizeLimitError(maximumBytes)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("could not read local PDF %s: %w", path, err)
	}
	if uint64(len(content)) > maximumBytes {
		return "", nil, localSizeLimitError(maximumBytes)
	}
	return filename, content, nil
}

func localSizeLimitError(maximumBytes uint64) error {
	return fmt.Errorf("local PDF exceeds configured size limit of %d bytes", maximumBytes)
}

func configuredProxy(value config.EnvValue) (proxy.EffectiveProxy, error) {
	raw, ok := value.AsString()
	if !value.IsPresent() || (ok && strings.TrimSpace(raw) == "") {
		return proxy.Direct(), nil
	}
	if !ok {
		return proxy.EffectiveProxy{}, fmt.Errorf("proxy URL must be valid UTF-8")
	}
	parsed, err := proxy.ParseProxyURL(raw)
	if err != nil {
		return proxy.EffectiveProxy{}, err
	}
	return proxy.Via(parsed), nil
}

func processSinglePDF(filename, outputPath string, maximumBytes uint64, load func() ([]byte, error)) fileResult {
	return processSinglePDFWith(filename, outputPath, maximumBytes, load, extractCleanedMarkdown)
}

func processSinglePDFWith(filename, outputPath string, maximumBytes uint64, load func() ([]byte, error), extract func(string, []byte, uint64) (string, error)) fileResult {
	result := fileResult{sourceName: safeDisplayName(filename), outputName: safeDisplayName(outputPath)}
	content, err := load()
	if err != nil {
		result.err = errorsText(err)
		return result
	}
	markdown, err := extract(filename, content, maximumBytes)
	if err != nil {
		result.err = err
		return result
	}
	if err := ensureOutputParent(outputPath); err != nil {
		result.err = err
		return result
	}
	if err := writeSingleMarkdown(outputPath, markdown); err != nil {
		result.err = err
		return result
	}
	return result
}

func extractCleanedMarkdown(filename string, content []byte, maximumBytes uint64) (string, error) {
	extracted, _, err := pdf.ProcessPDF(filename, content, maximumBytes, pdf.OutputCLI)
	if err != nil {
		return "", fmt.Errorf("PDF extraction failed: %w", err)
	}
	return extracted.Markdown, nil
}

func processFolderSource(ctx context.Context, files []remotePDF, outputDir, provider string, effective proxy.EffectiveProxy, maximumBytes uint64, stdout, stderr io.Writer) (bool, error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return false, fmt.Errorf("could not create output directory: %w", err)
	}
	if len(files) == 0 {
		fmt.Fprintln(stdout, "No direct PDF files found.")
		fmt.Fprintln(stdout, "Processed 0 PDF files; 0 failed.")
		return false, nil
	}
	results := processFiles(ctx, files, outputDir, provider, effective, maximumBytes)
	return reportResults(results, stdout, stderr), nil
}

func processFiles(ctx context.Context, files []remotePDF, outputDir, provider string, effective proxy.EffectiveProxy, maximumBytes uint64) []fileResult {
	names := outputNames(files)
	results := make([]fileResult, 0, len(files))
	for index, file := range files {
		result := fileResult{sourceName: safeDisplayName(file.Filename), outputName: names[index]}
		content, err := providers.DownloadExtractorPDF(ctx, provider, file, maximumBytes, effective)
		if err == nil {
			var markdown string
			markdown, err = extractCleanedMarkdown(file.Filename, content, maximumBytes)
			if err == nil {
				err = writeMarkdownOutput(filepath.Join(outputDir, names[index]), markdown)
			}
		}
		if err != nil {
			result.err = errorsText(fmt.Errorf("%s", safeErrorText(effective.RedactText(err.Error()))))
		}
		results = append(results, result)
	}
	return results
}

func outputNames(files []remotePDF) []string {
	stems := make([]string, len(files))
	counts := make(map[string]int, len(files))
	for index, file := range files {
		stems[index] = safeStem(file.Filename)
		counts[strings.ToLower(stems[index])]++
	}
	used := make(map[string]bool, len(files))
	names := make([]string, len(files))
	for index, file := range files {
		stem := stems[index]
		name := stem + ".md"
		if counts[strings.ToLower(stem)] > 1 {
			name = stem + "-" + shortDigest(file.ProviderID+"\x00"+file.Path) + ".md"
		}
		if used[strings.ToLower(name)] {
			base := shortDigest(file.ProviderID + "\x00" + file.Path)
			for disambiguator := index; ; disambiguator++ {
				name = fmt.Sprintf("%s-%s-%d.md", stem, base, disambiguator)
				if !used[strings.ToLower(name)] {
					break
				}
			}
		}
		used[strings.ToLower(name)] = true
		names[index] = name
	}
	return names
}

func shortDigest(value string) string {
	digest := sha256.Sum256([]byte(value))
	return fmt.Sprintf("%02x%02x%02x%02x", digest[0], digest[1], digest[2], digest[3])
}

func safeStem(filename string) string {
	stem := filename
	if extension := filepath.Ext(filename); strings.EqualFold(extension, ".pdf") {
		stem = strings.TrimSuffix(filename, extension)
	}
	var output strings.Builder
	for _, value := range stem {
		if unicode.IsControl(value) || strings.ContainsRune(`/\:*?"<>|`, value) {
			output.WriteByte('_')
		} else {
			output.WriteRune(value)
		}
	}
	stem = strings.TrimSpace(strings.Trim(strings.TrimSpace(output.String()), "."))
	if stem == "" || stem == "." || stem == ".." {
		return "document"
	}
	return stem
}

func ensureOutputParent(path string) error {
	parent := filepath.Dir(path)
	if parent == "." || parent == "" {
		return nil
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("could not create output directory: %w", err)
	}
	return nil
}

func writeSingleMarkdown(path, markdown string) error {
	parent := filepath.Dir(path)
	if parent == "" {
		parent = "."
	}
	file, err := os.CreateTemp(parent, ".kpapers-*.tmp")
	if err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	temporary := file.Name()
	cleanup := true
	defer func() {
		_ = file.Close()
		if cleanup {
			_ = os.Remove(temporary)
		}
	}()
	if _, err := io.WriteString(file, markdown); err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	if err := file.Chmod(0o644); err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	cleanup = false
	return nil
}

func writeMarkdownOutput(path, markdown string) error {
	if err := os.WriteFile(path, []byte(markdown), 0o644); err != nil {
		return fmt.Errorf("could not write Markdown output: %w", err)
	}
	return nil
}

func completionSummary(total, successes, failures int) string {
	return fmt.Sprintf("Processed %d PDF files; %d succeeded, %d failed.", total, successes, failures)
}

func fileFailureMessage(result fileResult) string {
	if result.err == nil {
		return ""
	}
	return fmt.Sprintf("Failed %s: %s", result.sourceName, safeErrorText(result.err.Error()))
}

func safeDisplayName(filename string) string {
	var output strings.Builder
	for _, value := range filename {
		if unicode.IsControl(value) {
			output.WriteRune('\uFFFD')
		} else {
			output.WriteRune(value)
		}
	}
	return output.String()
}

func reportResults(results []fileResult, stdout, stderr io.Writer) bool {
	successes, failures := 0, 0
	for _, result := range results {
		if result.err != nil {
			failures++
			fmt.Fprintln(stderr, fileFailureMessage(result))
		} else if result.outputName != "" {
			successes++
			fmt.Fprintf(stdout, "Wrote %s -> %s\n", result.sourceName, result.outputName)
		} else {
			failures++
			fmt.Fprintf(stderr, "Failed %s: extraction produced no output filename\n", result.sourceName)
		}
	}
	fmt.Fprintln(stdout, completionSummary(successes+failures, successes, failures))
	return failures > 0
}

func safeErrorText(message string) string {
	parts := strings.Fields(message)
	for index, part := range parts {
		if strings.Contains(part, "://") {
			parts[index] = "[URL redacted]"
		}
	}
	message = strings.Join(parts, " ")
	runes := []rune(message)
	if len(runes) > 500 {
		return string(runes[:500])
	}
	return message
}

func errorsText(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s", safeErrorText(err.Error()))
}
