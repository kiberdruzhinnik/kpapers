# Proposal

## Why

Several paragraph continuations in the supplied PDF still split at page boundaries. The quoted examples begin the next page with an opening guillemet, while the parenthetical example depends on real extracted line styling and geometry that the synthetic regression test does not model. The gap matters because the previous change was merged with tests that covered the quote cases only within one page.

## What Changes

- Join an opening-quote continuation across adjacent pages when the previous page ends with syntactically unfinished prose and the extracted text and layout support continuation.
- Make the open-parenthetical uppercase continuation work with the actual PDF line data, without weakening paragraph-boundary behavior for completed sentences.
- Add regression coverage for all reported page breaks using the supplied PDF or extracted line data that faithfully preserves its layout and styling.
- Invalidate cached PDF extraction when the corrected continuation behavior changes processing results.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Join quoted and parenthetical prose continuations across page boundaries while preserving genuine paragraph boundaries.

## Impact

- `src/pdf_processing.rs`: page-boundary continuation decisions and PDF extraction pipeline revision.
- PDF parsing unit or integration tests for quoted and parenthetical page-boundary continuations.
- Cached extracted PDF text and HTML, which must be regenerated under the updated pipeline revision.
