# Design

## Context

See `proposal.md` for the motivation and `specs/pdf-ingestion/spec.md` for the behavior contract. The current pipeline cleans Sponsr publication blocks after extracting article content, repairs high-confidence glyph mismatches using evidence from the same PDF, then exposes full text, first-page text, HTML, and Markdown. Cached output is keyed by the PDF processing revision.

## Goals / Non-Goals

**Goals:**

- Keep publication cleanup scoped to recognizable metadata at the Sponsr title/body boundary.
- Preserve source-backed numbers and URLs as complete tokens during glyph and spacing recovery.
- Apply the narrow ampersand-initialism correction consistently to all cached text representations.
- Ensure existing cached PDFs are reprocessed when the extraction behavior changes.

**Non-Goals:**

- Add OCR, change the primary PDF extraction engine, or add a new dependency.
- Normalize general punctuation or whitespace outside the specified uppercase initialism pattern.
- Rework the existing PDF page layout, image, or publication rendering pipeline.

## Decisions

### Keep Sponsr metadata recognition at the publication boundary

Apply the date, time, duration, and publisher checks only while identifying the leading publication block around an article title. Once article prose has begun, retain paragraphs even when they mention dates or times. Keep the content-length safeguard for normalized prose, and cover both short header metadata and body paragraphs in regression cases.

This favors boundary-aware cleanup over scanning the complete article for date-like strings. A global date/time removal pass could delete ordinary article text; treating every date-like block as body text would retain publication chrome.

### Repair complete values only when the PDF provides high-confidence evidence

Use the existing same-PDF glyph and positional evidence to repair missing text. Validate numeric values and URLs as whole tokens so a character recovered inside one does not create an internal space. If the glyph sequence cannot be matched confidently, preserve the conservative recovery behavior and leave the uncertain text unresolved.

This keeps `pdf_oxide` as the primary source and uses the existing pure-Go decoder as a constrained recovery path. OCR and uncorroborated URL destinations remain out of scope.

### Normalize initialisms after representation generation

Run the narrow single-letter uppercase ampersand pattern over full text, first-page text, HTML, and Markdown at the end of extraction finalization. This gives every downstream representation the same correction without changing general line joining or spacing rules. Tokens that do not match the uppercase initialism pattern remain untouched.

### Invalidate prior processed output through the PDF revision

Advance the PDF processing revision for changes to extraction or publication output, and document that unchanged source PDFs must be processed again on refresh. Keep the existing successful-cache fallback for failed refreshes. Include the revision and the corpus review in the operator/testing documentation so later behavior changes use the same invalidation and verification path.

## Risks / Trade-offs

- **A legitimate short body block may resemble publication metadata** → restrict removal to the title/body boundary and retain representative date/time prose in regression coverage.
- **A decoder may return plausible but incorrect token text** → require same-source positional/context agreement and skip ambiguous matches.
- **The initialism pattern may match a non-company token with the same shape** → keep the rule limited to one uppercase letter on each side of `&` and avoid general whitespace cleanup.
- **Old cached output may remain visible until refresh** → advance the processing revision and verify that the next refresh reprocesses unchanged source PDFs.

## Migration Plan

Use processing revision 63 for the updated output behavior. On refresh, reprocess PDFs whose source is unchanged but whose cached processing revision is older. If extraction fails, continue serving the last successful cached result.

## Open Questions

None.
