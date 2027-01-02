# Proposal

## Why

PDF pages containing only vector artwork and a printed page number can lose their visual content when text and vector-image extraction find nothing. The promotion classifier can also mistake an article's ordinary use of the word “реклама” for an advertisement, so both gaps need explicit behavior and regression coverage.

## What Changes

- Preserve visible content on otherwise text-empty, page-label-only PDF pages as bounded inline full-page images, while leaving genuinely blank pages omitted.
- Treat a leading `Реклама:` or `Реклама.` label as an advertisement signal without classifying an article solely because its body mentions “реклама”.
- Advance the PDF processing revision so cached outputs are regenerated with the corrected behavior.
- Add regression coverage and update PDF behavior and cache documentation.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: specify retention of standalone vector-only page content and conservative handling of advertisement labels during publication classification.

## Impact

- Affects the native `pdf_oxide` image extraction fallback, publication classification, and extraction cache identity in `internal/pdf`.
- Updates PDF behavior/cache documentation and Go regression tests.
- Does not change public APIs or add dependencies.
