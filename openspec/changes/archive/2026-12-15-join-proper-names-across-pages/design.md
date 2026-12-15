# Design

## Context

See proposal.md for the parsing failure. The page-boundary join decision is centralized in `src/pdf_processing.rs`. It already checks sentence-ending punctuation, continuation forms, heading candidates, text size, inline style, and horizontal alignment. Proper-name continuation needs to fit that decision path while preserving its paragraph-boundary safeguards.

## Goals / Non-Goals

**Goals:**

- Recognize likely multi-part personal names that continue from the last text line of one page to the first line of the next.
- Keep the joined text and inline styling in the same paragraph in extracted text and published HTML.
- Retain paragraph boundaries after completed sentences and avoid merging heading candidates.

**Non-Goals:**

- Add a named-entity recognition model, language-specific person-name database, or external dependency.
- Correct unrelated PDF text extraction, heading classification, or same-page paragraph detection.

## Decisions

- Extend the existing page-boundary continuation decision with a proper-name signal. Evaluate the signal only when the preceding text is unfinished, the boundary does not end in sentence-final punctuation, and existing body-text style and alignment checks pass. This uses the same evidence already required for other uppercase continuations.
- Identify a likely name sequence from capitalized name-like tokens at the end of the previous page and beginning of the next page. Support sequences with multiple given names, surnames, and historical or compound personal names, including `Гай Юлий Цезарь / Август Германик`. Keep this signal narrow to a capitalized sequence that spans the boundary. A capitalized first word by itself does not establish a join.
- Keep current heading-candidate checks as a final safeguard. Do not add a standalone capitalization fallback, since that could absorb a new paragraph into the previous one.
- Add regression cases for the supplied Caesar name, other multi-part name arrangements, and a page break where a new paragraph begins with a capitalized name. Verify both normalized extracted text and rendered HTML.

An NLP model could classify names more broadly, but it would add a dependency and still make uncertain predictions. A broad rule that joins any uppercase continuation would be simpler, but it would increase false paragraph merges. The parser-local token pattern is deterministic and keeps the current dependency footprint.

## Risks / Trade-offs

- Capitalization patterns are imperfect evidence. A paragraph that starts with a capitalized name after an unfinished-looking line could be joined accidentally. Requiring unfinished preceding text, compatible body text, matching alignment, a name-like sequence across the break, and no heading-candidate classification reduces this risk.
- Name capitalization varies by language and source typography. Regression coverage should include the Russian example and representative multi-part arrangements without claiming exhaustive language recognition.

## Migration Plan

No data migration is needed. A change to the extraction pipeline revision will cause cached PDFs to be reprocessed under the existing cache invalidation behavior.
