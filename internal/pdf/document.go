package pdf

import (
	"errors"
	"runtime"
)

const expectedNativeVersion = "0.3.83"

var ErrNativeUnavailable = errors.New("pdf_oxide cgo bridge is unavailable in this build")

type documentReader interface {
	Close() error
	PageCount() (int, error)
	ExtractPage(index int) (PageLayout, error)
}

type pageImageReader interface {
	ExtractPageImages(index int, lines []StyledLine, budget *ImageBudget) ([]PositionedImage, error)
}

// Document holds the native reader and the input slice for the reader's full
// lifetime. Keeping content reachable also protects the OpenFromBytes cgo call
// from early finalization while native code establishes ownership.
type Document struct {
	reader  documentReader
	content []byte
}

func (document *Document) Close() error {
	if document == nil || document.reader == nil {
		return nil
	}
	err := document.reader.Close()
	runtime.KeepAlive(document.content)
	document.reader = nil
	document.content = nil
	return err
}

func (document *Document) PageCount() (int, error) {
	if document == nil || document.reader == nil {
		return 0, errors.New("PDF document is closed")
	}
	return document.reader.PageCount()
}

func (document *Document) ExtractPage(index int) (PageLayout, error) {
	if document == nil || document.reader == nil {
		return PageLayout{}, errors.New("PDF document is closed")
	}
	return document.reader.ExtractPage(index)
}

// ExtractPageImages returns safe inline images associated with one page.
// Vector figures are considered when the page has no retained raster images.
func (document *Document) ExtractPageImages(index int, lines []StyledLine, budget *ImageBudget) ([]PositionedImage, error) {
	if document == nil || document.reader == nil {
		return nil, errors.New("PDF document is closed")
	}
	reader, ok := document.reader.(pageImageReader)
	if !ok {
		return nil, ErrNativeUnavailable
	}
	return reader.ExtractPageImages(index, lines, budget)
}
