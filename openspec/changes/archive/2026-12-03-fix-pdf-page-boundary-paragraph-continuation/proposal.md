# Proposal

## Why

The supplied PDF splits the sentence `Конечно, бояться Фукусимы-на-Одере` into separate paragraphs because the page break is followed by an uppercase word. This loses the source paragraph structure in published HTML even though the phrase is syntactically unfinished and the PDF's typography is continuous.

## What Changes

- Join uppercase page-boundary continuations when the preceding text is syntactically unfinished and the text styling and alignment are compatible.
- Preserve a paragraph break when a completed sentence is followed by a separate uppercase paragraph.
- Regenerate cached PDF extraction after the continuation behavior changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: refine page-boundary paragraph continuation behavior for syntactically unfinished prose followed by uppercase text.

## Impact

- `src/pdf_processing.rs`: page-boundary continuation recognition and extraction pipeline revision.
- `src/pdf_processing.rs` tests: supplied PDF continuation, completed-sentence boundary, and HTML paragraph output.
- Cached PDF extraction will be regenerated when the pipeline revision changes.
