# Baseline Results

Recorded on unmodified `src/`, `web/`, `migrations/`, and scripts at commit `5d846b17`.

## Rust

Command: `./scripts/check-rust.sh` (log: `/tmp/opencode/baseline-rust.log`)

- `cargo fmt --all -- --check`: pass
- `cargo fmt --manifest-path fuzz/Cargo.toml -- --check`: pass
- `cargo machete --with-metadata`: pass
- `cargo clippy --all-targets --locked`: pass
- fuzz `cargo clippy --all-targets --locked -- -D warnings`: pass
- `cargo test --all-targets --locked`: pass, 214 tests passed across 9 test binaries, 0 failed, 0 ignored.
  - `kpapers_api` unit tests: 185
  - `cli_logging`: 2, `cli_smoke`: 15, `migration_replay`: 4, `pdf_bold_formatting`: 1,
    `pdf_image_examples`: 2, `pdf_page_leaks`: 1, `snmi_publication_metadata`: 2,
    `sponsr_trailing_promotion`: 2

## Frontend

Command: `cd web && npm run check` (log: `/tmp/opencode/baseline-web.log`)

- lint: pass
- Vitest: 7 test files passed, 80 tests passed
- `tsc -b && vite build`: pass

## Integration E2E

Command: `./scripts/integration-e2e.sh`

The first run failed `web/tests/browser/operator-journey.spec.ts` with
`SyntaxError: Unexpected end of JSON input` while reading the documents response; the same
suite passed on an immediate rerun with no source changes (log:
`/tmp/opencode/baseline-e2e-rerun.log`, exit 0):

- UI E2E: 13 passed, 1 skipped (`miniflux-images.spec.ts`, requires `E2E_REFERENCE_PDF`), 0 failed.
- Miniflux E2E: passed (subscription, safe RSS items, promotional exclusion, stable GUIDs,
  no duplicates, refreshed content).

The recorded baseline for comparison after each phase is the green rerun.
