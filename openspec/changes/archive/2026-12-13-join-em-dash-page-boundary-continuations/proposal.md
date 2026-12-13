# Proposal

## Why

When a PDF page ends mid-sentence and the next page begins with an em dash, extraction currently treats the dash as a paragraph boundary. This splits one sentence into separate paragraphs in published text, as seen in the supplied PDF.

## What Changes

- Recognize a leading em dash as a possible continuation cue at a PDF page boundary when the preceding line is syntactically unfinished and layout and styling are compatible.
- Preserve paragraph breaks when an em dash begins a genuinely separate paragraph.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Extend page-boundary paragraph joining to support em-dash continuations.

## Impact

- Affects PDF text reconstruction and its boundary-continuation tests in `src/pdf_processing.rs`.
- No API or dependency changes.
