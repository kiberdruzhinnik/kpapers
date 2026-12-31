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

#### Scenario: Recover text when the native glyph mapping is corrupted
- **WHEN** `pdf_oxide` returns U+FFFD, omits glyph text, or merges positioned words across a source-proven word space in an otherwise extractable PDF
- **THEN** the Go adapter SHALL consult a pinned pure-Go glyph decoder on the same PDF bytes, match recovered glyph text to the affected positioned words using page position and surrounding text, and repair only high-confidence mismatches before the existing Go publication pipeline
- **AND** the adapter SHALL preserve `pdf_oxide` as the primary source for page order, layout, image extraction, and rendering, and SHALL NOT use OCR or replace a missing URL solely from a link destination
- **AND** when the pure-Go decoder cannot decode a missing URL glyph, the adapter MAY use an independently matching URL destination emitted by `pdf_oxide`'s Markdown extraction for the same PDF page, but only as a last-resort candidate matched against positioned text fragments; PDF link annotations are not required
- **AND** source-proven whitespace repair SHALL preserve the native text and punctuation sequence, skip ambiguous matches, and retain native word positions and style metadata
