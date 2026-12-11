# Proposal

## Why

PDF extraction can split one sentence into separate paragraphs when a page ends before an uppercase continuation that is syntactically required by the preceding phrase. In the supplied Russian PDF, “в упомянутом ув. Петром” continues as “Риме.” on the next page, but the published text separates it; this makes the article harder to read and changes the apparent structure.

## What Changes

- Extend page-boundary continuation behavior to recognize syntactically unfinished phrases followed by compatible uppercase continuations, while retaining paragraph breaks after completed sentences and layout-indicated paragraph boundaries.
- Add regression coverage for the supplied “Петром / Риме” case and for completed-sentence boundaries that must remain separate.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: refine how prose continuations and paragraph boundaries are determined across PDF page breaks.

## Impact

- Affects page-boundary continuation and paragraph rendering in `src/pdf_processing.rs`.
- Updates the `pdf-ingestion` behavioral contract and its regression coverage. No API or dependency changes are expected.
