# Proposal

## Why

PDF text extraction can split one paragraph across a page boundary when a line ends with an abbreviation such as `ув.`. The current continuation logic treats the abbreviation's period as sentence-ending punctuation, so the next page's lowercase continuation becomes a separate paragraph in the published text.

## What Changes

- Recognize abbreviation-ending text as possible continuation evidence across page boundaries and large within-page gaps.
- Use the following text, layout, and styling to distinguish continuations from genuine paragraph breaks.
- Preserve sentence-ending periods as paragraph boundaries when continuation evidence is absent.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Generalize paragraph continuation behavior for text ending in recognized abbreviations.

## Impact

- `src/pdf_processing.rs`: continuation and paragraph-boundary decisions.
- PDF-ingestion behavior and its regression coverage; no public API or dependency changes are expected.
