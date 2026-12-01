# Design

## Context

See [proposal.md](proposal.md) for the observed output. Sponsr cleanup is in the existing filename-title repair path. It removes recognized metadata in consecutive blocks, but its date recognizer requires an hour/minute value, so a date-only block stops cleanup before a following duration can be removed. The output contract is in [specs/pdf-ingestion/spec.md](specs/pdf-ingestion/spec.md).

## Goals / Non-Goals

**Goals:**

- Keep the exact filename-derived title as the first `<h2>`.
- Remove a recognized sequence of date and duration blocks immediately after that title, from HTML and the corresponding text representations.
- Stop cleanup at the first non-metadata article block.

**Non-Goals:**

- Strip publisher words from the filename-derived title.
- Search through article body content for later dates or duration mentions.
- Change general PDF heading levels or the handling of Sponsr metadata before the title.

## Decisions

- Extend the existing Sponsr metadata classifier to recognize a standalone Russian date without requiring a time. Use the same recognition in the pre-title and post-title cleanup paths so date-only formats behave consistently.
- After identifying/removing the filename title block, consume only the contiguous leading run of recognized publication metadata. This handles date then duration (or the reverse) while preserving the first article paragraph and any later content. Do not scan beyond an unknown block: a number or date in article prose is not enough reason to delete it.
- Treat a reading-duration block as metadata only when the block is a short duration value with a numeric quantity and supported duration unit. This avoids classifying ordinary prose that mentions minutes or years as publication chrome.
- Rebase HTML, first-page text, and full text from the same corrected leading block sequence. Update the extraction revision so unchanged PDFs are reprocessed.
- Alternatives considered: remove all date- or duration-like lines from the whole document (risks deleting article content), or remove only a timestamp (does not cover the supplied date-only case).

## Risks / Trade-offs

- [Date parsing could match an article date] → Require a standalone metadata-shaped date block in the adjacent post-title preamble.
- [Duration text can appear in prose] → Require a numeric duration value and stop cleanup at the first unrecognized block.
- [HTML and plain text can diverge] → Rebuild all leading representations from the same removed metadata sequence and cover each in focused tests.

## Migration Plan

No persisted data migration is needed. Increment the PDF extraction/cache revision so existing source PDFs are reprocessed on their next refresh. Reverting the code and revision restores the prior cache identity and behavior.
