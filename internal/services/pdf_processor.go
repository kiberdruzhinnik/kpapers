package services

import "github.com/kiberdruzhinnik/kpapers/internal/pdf"

// NativePDFProcessor binds refresh orchestration to the pdf_oxide pipeline.
type NativePDFProcessor struct{}

func (NativePDFProcessor) CacheFingerprint(sourceFingerprint string) string {
	return pdf.CacheFingerprint(sourceFingerprint)
}

func (NativePDFProcessor) ProcessPDF(filename string, content []byte, maximumBytes uint64, output PDFOutput) (ProcessedPDF, error) {
	mode := pdf.OutputCLI
	if output == OutputPublication {
		mode = pdf.OutputPublication
	}
	extracted, classification, err := pdf.ProcessPDF(filename, content, maximumBytes, mode)
	if err != nil {
		return ProcessedPDF{}, err
	}
	return ProcessedPDF{
		FullText: extracted.FullText, FirstPage: extracted.FirstPage, HTML: extracted.HTML,
		PageCount: extracted.PageCount, Classification: classification,
	}, nil
}
