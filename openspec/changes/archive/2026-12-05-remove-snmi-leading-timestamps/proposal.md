# Proposal

## Why

Skladchik daily PDFs include a publication date and time as the first heading before the article title. That timestamp can still appear in published content even though it is metadata, obscuring the article's actual opening. The filename and RSS item title should continue to use the filename date (`YYYY-MM-DD`).

## What Changes

- Ensure parsed content for СНМИ PDFs omits a standalone leading `DD.MM.YYYY HH:MM` heading.
- Preserve the filename and RSS item title as `YYYY-MM-DD`.
- Cover both supplied examples, dated `2026-12-04` and `2026-11-05`, and preserve timestamps appearing within article content.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Clarify and ensure leading СНМИ publication date/time metadata is removed from parsed and published content while filename-derived titles remain unchanged.

## Impact

Affected areas include PDF post-processing and its cached/publication outputs, with regression coverage for the supplied Skladchik PDFs. RSS title generation remains filename-based and unchanged.
