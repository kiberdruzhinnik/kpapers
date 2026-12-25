# Design

## Context

See `proposal.md` for motivation. Current constraints that shape the work:

- `src/lib.rs` publicly exposes every module; integration tests and `src/bin/kpapers-extract.rs` import `kpapers_api::pdf_processing::*`, `providers::*`, and `proxy::*` directly. `src/main.rs` embeds its router tests and a small test harness.
- CI runs `cargo fmt`, `cargo machete`, strict Clippy (denying `unwrap_used`, `cognitive_complexity`, `too_many_lines`, `too_many_arguments`), Rust tests, frontend lint/Vitest/build, and Compose-based Playwright + Miniflux E2E.
- SQLite schema is migration-driven (8 migrations). Existing migration tests replay migrations manually.
- Shared policy expressions currently duplicated in `feed_api.rs`, `export.rs`, and `rss.rs`: the publishability override `CASE COALESCE(sd.promotional_override, sd.promotional_classification) ...` and the active feed/year/month join chain.
- Extraction/output behavior is deterministic for a given input PDF and filename. RSS includes a wall-clock `lastBuildDate`, and export uses `zip::write::SimpleFileOptions::default()`; exact golden snapshots therefore rely on an injected clock seam for RSS and deterministic ZIP metadata.
- No new runtime dependencies are desired.

## Goals / Non-Goals

**Goals:**

- Establish executable evidence of current external behavior before structural moves, so each refactor phase can be verified as behavior-preserving.
- Make persistence, configuration, errors, and workflow orchestration explicit and unit-testable without HTTP requests.
- Reduce `pdf_processing.rs` to a thin facade over cohesive internal modules with site-specific logic isolated.
- Keep every phase independently shippable and revertible.

**Non-Goals:**

- Any requested behavior change, bug fix, validation tightening, new endpoint, schema migration, extraction-rule change, CSS change, or CLI flag change.
- Introducing a DI framework, async trait abstraction over SQLite, new crates, or a new service/process boundary.
- Upgrading or removing the vendored `pdf_oxide` patch, or cleaning unrelated repository artifacts beyond stale testing docs.

## Decisions

### 1. Regression harness is phase zero, with golden output snapshots

Add characterization tests before touching production code:

- **Golden outputs**: commit expected outputs as files under `tests/fixtures/golden/` (no new dependency). A small test helper compares actual to committed golden text/bytes and fails with a diff summary. Extraction goldens (`extracted_text`, `first_page`, `sanitized_html`, markdown, classification) cover every fixture PDF under `tests/fixtures/`.
- **Exact snapshots**: HTML, markdown, extracted text, RSS XML, and raw export ZIP bytes are all compared byte-for-byte against committed goldens for the current fixture corpus; updates are explicit in PR review. To keep exact XML/ZIP snapshots stable without changing runtime behavior, RSS rendering takes an explicit `now` value (production supplies `Utc::now()`, tests supply a fixed instant), and ZIP entry metadata is pinned to fixed deterministic values if the crate default is not stable. Production-visible output stays identical.
- **HTTP contracts**: extend router tests to cover every management and public route's success shape, status-code-only responses, auth gate, malformed input, and 404/409 paths, capturing the current status codes and bodies exactly.
- **Persistence semantics**: repository tests assert current SQL outcomes, ordering, and cascades for activation filters, publishability overrides, review-queue predicate, archive/restore, and export scoping.
- **Scheduler**: retain fixed-clock tests and add coverage for pending-job processing, duplicate suppression, and discovery-schedule handoff boundaries.

Alternative: rely only on E2E suites. Rejected: E2E is slow, Docker-dependent, and does not localize extraction/repository diffs.

### 2. Layer boundaries: repositories -> services -> thin HTTP handlers

- `src/repositories/` owns all `sqlx` queries. Shared SQL policy fragments (active-scope joins, effective publication classification, review predicate) are defined once and reused. Domain-level pure helpers (validation, activation/publishability rules) live in `src/domain/`.
- `src/services/` owns workflows: document extraction/caching/status updates, refresh job processing, forum discovery persistence/locking, export manifest assembly, feed/year/month operations. Services take `&SqlitePool`, `&AppConfig`, and explicit clock values where time matters.
- HTTP handlers (`feed_api`, `forum_search`, `export`, `rss`, `proxy_settings`, `auth`) keep extraction, validation, and response formatting only, delegating to services/repositories.
- Repository functions return `Result<_, sqlx::Error>`; services return `Result<_, AppError>`.

Alternative: repositories returning domain models with a DAO trait. Rejected as unnecessary abstraction for a single SQLite database; plain functions over `&SqlitePool` are simpler and match existing style.

### 3. Central configuration and error mapping

- `src/config.rs` defines `AppConfig` loaded once from environment variables using the current names, defaults, and parsing rules (`DATABASE_URL`, `MAX_PDF_BYTES`, `PUBLIC_BASE_URL`, refresh intervals, discovery intervals, etc.). `main` and CLI load it once; services accept `&AppConfig`. Env-based constructors remain available for existing tests, with explicit struct construction for new tests.
- `src/error.rs` defines `AppError` covering invalid input (400), unauthenticated/forbidden (401/403), not found (404), conflict (409), upstream failure (502), and internal failure (500). `IntoResponse` preserves existing status codes and empty/JSON body shapes. Internal errors emit structured `tracing` events without leaking proxy credentials or signed URLs.

Alternative: keep `StatusCode` returns and only move SQL. Rejected: error paths are part of the contract and need logging consistency.

### 4. Split `pdf_processing` behind a stable facade

Keep `pub mod pdf_processing` in `src/lib.rs` as a facade re-exporting public items from `src/pdf/` so existing CLI and integration-test imports do not change:

- `pdf/extract.rs` — `pdf_oxide` invocation, page extraction, budgets.
- `pdf/layout.rs` — styled lines, continuation/page-boundary/abbreviation/hyphenation/quote rules, paragraph merging.
- `pdf/site/` — `sponsr.rs`, `skladchik.rs`, `snmi.rs`, `newsdesk.rs`, `crimsonanalytics.rs` and classification heuristics.
- `pdf/render.rs` — safe HTML generation, markdown conversion, escaping, heading normalization.
- `pdf/images.rs` — image decode/optimization/vector rendering and validation.
- `pdf/mod.rs` — facade types (`ExtractedText`) and re-exports.

All moves are mechanical first: existing functions and tests move alongside their owning submodule; public signatures and output strings stay identical.

Alternative: independently rewrite heuristics while splitting. Rejected: guarantees behavior drift.

### 5. One pure extraction pipeline shared by API, scheduler, and CLI

Define a pure pipeline function (e.g. `services::extraction::process_pdf(filename, bytes, config) -> Result<ProcessedDocument, ExtractionError>`) that runs extraction, site post-processing, heading normalization, markdown conversion, and classification. The API service adds DB caching/status handling around it; the CLI calls the same pipeline; the scheduler calls the same API service rather than duplicating behavior. Existing provider dispatch inside `extract_document` becomes a small deterministic dispatch helper shared by list/download.

Alternative: trait-based provider registry. Rejected for three providers; a match-based dispatch keeps static compilation and existing provider modules intact.

### 6. Frontend route/session extraction

Move `routeFromPath`, path builders, and sidebar storage helpers out of `web/src/App.tsx` into `web/src/lib/routing.ts` with Vitest coverage. Optionally extract session orchestration and Overview into focused modules/hooks. Component contracts remain validated by existing `App.test.tsx` and browser suites.

Alternative: leave `App.tsx` untouched. Accepted only if phase priority runs out; it is the lowest-risk area and listed last.

## Risks / Trade-offs

- **Golden snapshot brittleness** → Keep exact goldens scoped to the existing fixture corpus; remove nondeterminism only through clock/metadata seams; require intentional diffs in PR reviews.
- **Behavior drift hidden in error/ordering paths** → Freeze route contracts, status codes, and SQL ordering/overrides in tests before each move.
- **Moving tests verbatim can renumber coverage** → Move tests with their functions first without rewriting assertions; only add new tests afterward.
- **Strict Clippy limits on moved code** → Split mechanically along function groups; avoid logic changes to satisfy lints.
- **Public crate API breakage** → Preserve `kpapers_api::pdf_processing`, provider, proxy, and module paths via facade/re-exports; compile tests and `kpapers-extract` after every phase.
- **SQL refactor touching hot predicates** → Migrate one shared predicate/consumer group at a time with repository tests passing at each step.
- **Time-dependent behavior** → Inject explicit `now` values into service/scheduler/export rendering functions while keeping current runtime call sites using `Utc::now()`.

## Migration Plan

Phases are sequential, each leaves the repo fully green, and each is independently revertible:

1. Baseline: run existing Rust/frontend/integration suites and record results.
2. Add regression harness and exact golden fixtures; the only production edit allowed is deterministic seams (injected RSS clock, fixed ZIP metadata) that preserve runtime output.
3. Extract repositories + domain predicates; migrate all SQL consumers; verify route/repository/E2E suites.
4. Split `pdf_processing` behind the facade; verify golden + unit + E2E extraction suites.
5. Introduce config/error/services, shared extraction pipeline, provider dispatch, thin handlers; verify route + scheduler + CLI + E2E suites.
6. Frontend routing/session extraction; verify Vitest + Playwright.
7. Refresh `docs/testing.md` to match modules and test suites.

Rollback for any phase is a git revert; no schema migrations or feature flags are introduced. Finally run the full canonical validation (`./scripts/check-rust.sh`, `cd web && npm run check`, `./scripts/integration-e2e.sh`) after the complete stack and after each risky phase.
