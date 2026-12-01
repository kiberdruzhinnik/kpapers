# Proposal

## Why

PDF extraction splits some paragraphs when a continuation begins with an uppercase word or a quoted phrase, including across page boundaries and large within-page gaps. The resulting extracted text and HTML insert paragraph breaks into sentences and phrases that continue in the PDF.

## What Changes

- Extend paragraph continuation handling to recognize uppercase and quoted continuations when text and layout indicate an unfinished phrase.
- Preserve true paragraph boundaries when the text is complete or the PDF layout indicates a new paragraph.
- Add parser regression coverage for all four reported Russian examples in extracted text and HTML.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: refine wrapped-line and page-boundary continuation behavior for uppercase and quoted continuations.

## Impact

- `src/pdf_processing.rs`: page-boundary and large-gap paragraph reconstruction and tests.
- `openspec/specs/pdf-ingestion/spec.md`: paragraph continuation behavior.
