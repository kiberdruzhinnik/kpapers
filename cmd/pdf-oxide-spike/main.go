//go:build pdf_oxide_spike

package main

import (
	"fmt"
	"os"
	"runtime"

	pdfoxide "github.com/yfedoseev/pdf_oxide/go"
)

const expectedNativeVersion = "0.3.82"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: pdf-oxide-spike <pdf-path>")
	}

	version := nativePDFoxideVersion()
	if version != expectedNativeVersion {
		return fmt.Errorf("linked pdf_oxide version is %q, want %q", version, expectedNativeVersion)
	}

	content, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("read PDF fixture: %w", err)
	}
	doc, err := pdfoxide.OpenFromBytes(content)
	if err != nil {
		return fmt.Errorf("open PDF fixture: %w", err)
	}
	defer func() {
		_ = doc.Close()
		runtime.KeepAlive(content)
	}()

	pageCount, err := doc.PageCount()
	if err != nil {
		return fmt.Errorf("count PDF pages: %w", err)
	}
	if pageCount < 1 {
		return fmt.Errorf("fixture has no pages")
	}

	fmt.Printf("native_pdf_oxide_version=%s\npage_count=%d\n", version, pageCount)
	return nil
}
