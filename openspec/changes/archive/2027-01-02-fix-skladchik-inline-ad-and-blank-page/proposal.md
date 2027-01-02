# Proposal

## Why

PDFs from Skladchik's "for review" Cloud Mail folders (for example `https://cloud.mail.ru/public/2XTs/DffoivqV5`) still publish Skladchik promotional chrome in extracted text, HTML, and Markdown even though the blue closing ad page itself is removed. Both sampled articles leak the four-line `Этот курс приобретен честной совместной покупкой...` block and its `DD month HH:MM` timestamp above the article title; one also ends with a blank 1200x1696 `<img>` rendered from an empty separator page, and its filename causes `[skladchik.org]` to replace the real article heading while demoting the real heading to `<h3>`.

## What Changes

- Remove a recognizable leading inline Skladchik course-purchase block on PDF page 1 (`Этот курс приобретен честной совместной покупкой...`, `skladchik.org`, `sklad.ch` link) together with its immediately following publication timestamp line (`01 янв 08:30` / `02 янв 08:30`) when it precedes the article title, without removing pages whose article prose merely mentions `skladchik.ORG`.
- Exclude thin page-edge hairline/border artifacts in the outer page margin from standalone page-artwork detection, so a textless blank separator page with only a faint bottom-edge hairline no longer emits a full-page white fallback JPEG after the adjacent boundary ad page is removed.
- Treat a trailing `[skladchik.org]` tag as a provider suffix with or without a preceding space in filename-derived display titles and Sponsr filename title extraction, and never treat `[skladchik.org]` itself as a Sponsr category headline.
- Bump the PDF extraction pipeline revision (`pdf-text-v62` to `pdf-text-v63`) so cached extractions, RSS HTML, and exported Markdown are recomputed.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `pdf-ingestion`: extend ad and preamble cleanup to the leading inline Skladchik purchase block with its timestamp; exclude page-edge hairline artifacts from standalone page artwork; extend provider suffix normalization to space-less `[skladchik.org]` suffixes and exclude that tag from Sponsr filename title repair.

## Impact

- Code: `internal/pdf/site.go` (ad predicates, page/line cleanup, filename suffix and Sponsr title handling), `internal/pdf/images.go` (outer page-margin hairline exclusion in standalone artwork detection), `internal/pdf/extract.go` (cleanup wiring and `extractionPipelineRevision` 62 -> 63).
- Tests: pure-Go unit tests in `internal/pdf` (`site_test.go`, `site_regression_test.go` or a focused new test file, fingerprint assertions in `extract_test.go` and `internal/services/pdf_processor_test.go`), plus native-tagged integration tests and fixtures for the two reported PDFs under `internal/pdf/testdata/skladchik-chrome/`.
- Docs: update pipeline revision references in `docs/pdf-behavior.md` and `docs/refresh-and-cache.md` (`docs/testing.md` revision mention if applicable).
- APIs and dependencies: none. Cache keys change via `CacheFingerprint` (`pdf-text-v63:pdf_oxide:...`); no schema migration. On next refresh cached PDFs re-extract automatically, with last-success retention on failure.
