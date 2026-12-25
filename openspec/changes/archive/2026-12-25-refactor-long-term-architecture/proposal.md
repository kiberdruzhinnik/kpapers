# Proposal

## Why

The product behavior is well specified and guarded by CI, but internal seams have eroded enough that routine changes are risky: a 6,800-line `pdf_processing` module owns extraction, layout heuristics, site-specific cleanup, rendering, escaping, and image handling; SQL and shared policy predicates are duplicated across eight modules; handlers and the scheduler mix HTTP/background orchestration with business logic and environment reads; and `docs/testing.md` already refers to a repository layer that does not exist. Before adding more feeds, providers, or extraction rules, the codebase needs a behavior-preserving restructure backed by a regression harness that proves zero regressions.

## What Changes

- Add a characterization and regression harness **before** production refactoring: full HTTP route contract coverage, golden snapshots of extraction/export/RSS output across the existing fixture corpus, repository/policy tests that pin current SQL semantics, and fixed-clock scheduler coverage.
- Introduce a persistence layer (`src/repositories/`) and shared domain predicates so activation/scope joins and publishability overrides exist in one place.
- Split `pdf_processing` into cohesive modules (extraction, layout/continuation rules, site adapters, safe HTML/markdown rendering, image budgets/optimization) while preserving its public API and byte-identical outputs.
- Introduce typed configuration, a single application error type with consistent status mapping and structured logging, a service layer for extraction/refresh/discovery/export, provider dispatch, and thin HTTP handlers.
- Route the API, scheduler, and extractor CLI through one shared extraction service so pipeline steps cannot diverge.
- Extract route parsing and session/orchestration concerns out of `web/src/App.tsx` (lower priority, behavior-preserving).
- Refresh `docs/testing.md` to match the real module layout and test assets.
- Explicitly out of scope: no changes to HTTP routes or payloads, database schema/migrations, RSS/HTML/markdown output, extraction rules, UI behavior, deployment, or CLI flags.

## Capabilities

### New Capabilities

None. This is a behavior-preserving internal refactor; no system behavior is added, changed, or removed.

### Modified Capabilities

None. Implementation structure changes only; existing capability specs remain the contract.

## Impact

- Rust modules: `src/pdf_processing.rs` (split), `src/feed_api.rs`, `src/forum_search.rs`, `src/export.rs`, `src/rss.rs`, `src/scheduler.rs`, `src/providers/*`, `src/db.rs`, `src/proxy*.rs`, `src/main.rs`, `src/bin/kpapers-extract.rs`, plus new `config`, `error`, `domain`, `repositories`, `services`, and `pdf` modules.
- Tests: new regression/contract suites and golden fixtures; existing unit, router, fixture, fuzz, Playwright, and Miniflux E2E tests must continue to pass unchanged.
- Frontend: `web/src/App.tsx` route/session extraction with existing tests as the contract.
- Docs/tooling: `docs/testing.md` refreshed, `scripts/check-rust.sh` unchanged in contract (may include new test selection if split), no new runtime dependencies.
- No API, schema, output, or deployment breaking changes.
