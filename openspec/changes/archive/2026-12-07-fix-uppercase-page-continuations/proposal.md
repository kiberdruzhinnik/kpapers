# Proposal

## Why

PDF paragraphs can be split when a page ends mid-sentence and the next page begins with a capitalized word. Two supplied Russian PDFs show three examples: `... если вы помогаете Его` continues as `Превосходительству Генерал-Адмиралу...`; `... «самое безопасное место для форсирования` continues as `Мары»`; and `... не ежегодные послания покойного` continues as `Баффетта акционерам...`. The resulting paragraph breaks interrupt sentences in extracted text and published HTML.

## What Changes

- Improve page-boundary continuation detection so uppercase text can continue syntactically unfinished prose when typography and alignment support a continuation.
- Preserve paragraph boundaries when the preceding text is complete or layout indicates a new paragraph; capitalization alone will not imply continuation.
- Add regression coverage for all three supplied examples and for an uppercase new paragraph after a completed sentence.
- Reprocess cached extraction output after the behavior changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: clarify continuation behavior for uppercase words at page boundaries while retaining genuine paragraph boundaries.

## Impact

- `src/pdf_processing.rs`: page-boundary continuation classification and extraction regression coverage.
- `openspec/specs/pdf-ingestion/spec.md`: behavior contract for joining unfinished prose across pages.
- Cached extracted text and HTML may be regenerated under a revised extraction pipeline fingerprint.
