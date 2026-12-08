# Proposal

## Why

The supplied nine-page PDF is extracted with its final Skladchik advertisement assigned to extracted page 4, where its copy and images leak into the article flow. That misplaced page shifts the page-position check so printed labels 4 through 8 remain, and its left-aligned footer shifts the renderer's global indentation baseline so ordinary article paragraphs are emitted as a blockquote.

## What Changes

- Keep content from dedicated promotional pages out of extracted text, HTML, Markdown, and inline images even when extraction places that page's material inside the article flow.
- Remove standalone printed page labels after recognized promotional pages are excluded from the extracted page sequence.
- Determine quote formatting from article layout rather than an unrelated page's leftmost text, preserving genuine indented quotations.
- Add regression coverage using the supplied PDF and assert that article text and its legitimate illustration remain while promotional text, QR/artwork, page labels, and false blockquote markup are absent.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: remove promotional page leaks and printed page labels despite extraction ordering, and avoid converting ordinary article text into blockquotes due to unrelated page margins.

## Impact

- `src/pdf_processing.rs`: page/text/image association, promotional-page filtering, printed page-label cleanup, and quote detection.
- `tests/` and PDF fixtures: regression coverage for the supplied PDF's leaked page content and numbering.
- `openspec/specs/pdf-ingestion/spec.md`: update the behavior contract for promotion removal, page-label removal, and quote formatting.
- Cached PDF extraction output will need regeneration under a new extraction pipeline revision after implementation.
