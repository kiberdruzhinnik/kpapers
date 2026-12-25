# Tasks

## 1. Baseline and regression harness

- [x] 1.1 Run `./scripts/check-rust.sh`, `cd web && npm run check`, and `./scripts/integration-e2e.sh` on the unmodified tree; record the baseline results and keep them for comparison after every phase.
- [x] 1.2 Add a committed golden-file snapshot helper under `tests/support/` (no new crate) with a pass/fail self-test proving mismatches fail with a readable diff; verify with `cargo test`.
- [x] 1.3 Add extraction golden snapshots for every PDF under `tests/fixtures/` covering full text, first page, safe HTML, markdown, and promotion classification; verify with `cargo test` that all fixture goldens match current output.
- [x] 1.4 Add exact byte-for-byte golden snapshots for RSS XML (adding an injected-clock parameter to RSS rendering while production still passes `Utc::now()`) and raw export ZIP bytes (pinning fixed deterministic ZIP metadata if the default is unstable) for feed, year, and month scopes; verify with `cargo test` that outputs match current behavior.
- [x] 1.5 Extend HTTP router tests to cover every public and management route's current status codes, bodies, auth gate, malformed input, and 404/409 paths; verify with `cargo test`.
- [x] 1.6 Add policy characterization tests through existing entry points proving promotional overrides, archive/restore, review-queue selection, and export scope filters behave identically across RSS, export, overview, and document listing; verify with `cargo test`.

## 2. Persistence and domain predicates

- [x] 2.1 Add `src/domain/` with pure helpers for effective publication classification, input validation, and scope activation, with unit tests covering all current rule values; verify `cargo test` and that handlers still produce the same HTTP outcomes.
- [x] 2.2 Add `src/repositories/` for feeds, years, months, source documents, cached content, overview, and review queue, defining the active-scope and publishability SQL predicates once; migrate `feed_api.rs` queries and add repository tests for ordering, filtering, and deletion cascades; verify with `cargo test`.
- [x] 2.3 Migrate `export.rs`, `rss.rs`, and `proxy_settings.rs` to the shared repositories/predicates and add repository tests for every export scope and public/private document selection; verify golden, contract, and router tests pass.
- [x] 2.4 Migrate `forum_search.rs` settings/search queries and `scheduler.rs` job/refresh queries to repositories with tests reproducing current fixed-clock scheduling and discovery behavior; verify `cargo test`.
- [x] 2.5 Update the affected rows of `docs/testing.md` to describe the new repository/domain tests accurately; verify every referenced path exists.

## 3. PDF pipeline split

- [x] 3.1 Create `src/pdf/` and convert `src/pdf_processing.rs` into a thin facade re-exporting the existing public API; verify `cargo test --all-targets` and that `tests/*.rs` and `kpapers-extract` compile unchanged.
- [x] 3.2 Move PDF extraction and image budget/optimization functions and their tests verbatim into `src/pdf/extract.rs` and `src/pdf/images.rs`; verify all existing unit and golden extraction tests pass.
- [x] 3.3 Move styled-line construction, continuation/page-boundary rules, hyphenation, quote handling, and paragraph merging with their tests verbatim into `src/pdf/layout.rs`; verify all existing unit and golden extraction tests pass.
- [x] 3.4 Move Sponsr, Skladchik, SNMI, newsdesk, and crimsonanalytics cleanup/classification logic with their tests verbatim into `src/pdf/site/` modules; verify all existing unit and golden extraction tests pass.
- [x] 3.5 Move HTML rendering/safe markup, markdown conversion, escaping, and heading helpers with their tests verbatim into `src/pdf/render.rs`; verify `src/pdf_processing.rs` contains only facade/re-export code and all tests pass.
- [x] 3.6 Update the `src/pdf_processing.rs` row of `docs/testing.md` to point at the new `src/pdf/*` modules; verify every referenced path exists.

## 4. Configuration, errors, services, and thin handlers

- [x] 4.1 Add `src/config.rs` with typed config preserving current environment names, defaults, and parsing rules, with tests for defaults and invalid values; replace direct environment reads in production paths and verify `cargo test`.
- [x] 4.2 Add `src/error.rs` with an application error type whose response mapping preserves current status codes and empty/JSON body shapes, with unit tests for each variant; verify router contract tests pass.
- [x] 4.3 Add a pure shared extraction pipeline in `src/services/extraction.rs` and route `extract_document`, scheduler job processing, and `kpapers-extract` through it; verify golden extraction tests, CLI tests, and scheduler tests pass.
- [x] 4.4 Move workflow orchestration (feed/year/month operations, review updates, refresh queueing, export assembly) out of `feed_api.rs`, `export.rs`, and `rss.rs` into services, leaving handlers to parse/format and delegate; verify HTTP contract and router tests pass.
- [x] 4.5 Replace provider matching duplicated in extraction with a single deterministic provider dispatch helper for listing/downloading; add tests covering both supported providers and rejection of unknown providers; verify provider tests pass.
- [x] 4.6 Ensure internal service errors emit structured tracing events with URL/proxy redaction and that stored document errors match current redaction behavior; verify logging and redaction tests pass.
- [x] 4.7 Update `docs/testing.md` for the config, error, service, and handler boundary changes; verify every referenced path and command exists.

## 5. Frontend routing and session extraction

- [x] 5.1 Extract route parsing, path builders, and sidebar storage helpers from `web/src/App.tsx` into `web/src/lib/routing.ts` with Vitest coverage for valid/invalid routes; verify `cd web && npm test`.
- [x] 5.2 Extract session lifecycle and Overview data handling where it removes coupling from `App.tsx` without changing behavior; verify `cd web && npm test && npm run build` and existing browser journey tests still pass.

## 6. Final integration verification

- [x] 6.1 Run `./scripts/check-rust.sh`, `cd web && npm run check`, and `./scripts/integration-e2e.sh`; verify all suites pass and compare against the recorded baseline with no behavior regressions.
- [x] 6.2 Confirm `git diff` introduces no route, schema, or output changes beyond refactoring (no new migrations, no public API removals without facade re-exports) and that exact golden fixtures passed without modification; verify with review of the change diff.

## 7. Verification follow-up

- [x] 7.1 Store raw extraction HTML and Markdown goldens, including inline images. Verify that the raw outputs reproduce the previous image digests and that extraction and RSS/ZIP golden tests pass.
- [x] 7.2 Move scheduled refresh and forum discovery orchestration into services while keeping existing public entry points. Verify the canonical Rust checks and browser and Miniflux integration suites.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result.
