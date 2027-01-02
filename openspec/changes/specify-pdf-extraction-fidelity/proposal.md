# Proposal

## Why

A review of 37 public PDF folders found extraction cases the current specification does not state clearly: Sponsr cleanup can mistake ordinary body prose containing dates and times for publication metadata, recovered characters inside numbers and URLs must remain contiguous, and spacing between letters in uppercase ampersand initialisms can corrupt names such as `S&P` and `E&Y`. The `pdf-ingestion` capability already covers general glyph recovery and Sponsr cleanup, so this change makes these boundary cases explicit and regression-checkable.

## What Changes

- Clarify that Sponsr cleanup removes identifiable publication metadata while preserving body paragraphs that mention dates or times.
- Specify that high-confidence glyph recovery preserves complete numeric values and URLs without inserting token-breaking spaces, while ambiguous recovery remains conservative and does not add OCR.
- Specify normalization of spaces inside single-letter uppercase ampersand initialisms across extracted text, first-page text, HTML, and Markdown.
- Record cache invalidation and corpus-review checks for the updated extraction behavior.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: define Sponsr body preservation, source-backed recovery of complete values and URLs, and normalization of uppercase ampersand initialisms.

## Impact

The change affects the `internal/pdf` cleanup and output normalization pipeline, its regression coverage, the PDF processing revision and cache documentation. It adds no API or dependency changes and keeps the existing no-OCR extraction policy.
