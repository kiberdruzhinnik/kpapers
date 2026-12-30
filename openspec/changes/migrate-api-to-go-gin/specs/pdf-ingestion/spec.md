# Spec Delta

## MODIFIED Requirements

### Requirement: Extract eligible PDFs with pdf_oxide default text extraction
The system SHALL use the `pdf_oxide` default text-line extraction path through the `pdfoxide` Go bindings for every eligible PDF, without OCR, and SHALL NOT switch to another extraction engine when conversion fails.

#### Scenario: Convert an eligible multi-page PDF
- **WHEN** an eligible PDF is refreshed
- **THEN** `pdfoxide` extracts each page with the `pdf_oxide` text-line extraction API and the page's available word and character layout data, preserving available text, run styling, and page reading order for the existing publication pipeline

#### Scenario: Conversion fails
- **WHEN** `pdf_oxide` cannot open or extract text from a PDF
- **THEN** the system records an ingestion error and preserves the last successfully processed content

#### Scenario: Scanned-only PDF has no extractable text
- **WHEN** a PDF contains only scanned pages and OCR is not enabled
- **THEN** the system reports extraction failure rather than publishing empty or incomplete output
