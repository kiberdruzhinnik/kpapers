# Proposal

## Why

The project currently builds `pdf_oxide` 0.3.81 from a locally vendored tree with local patches and maintenance workflow overhead. We want to consume upstream crates.io `pdf_oxide` unmodified with zero patches, omit upstream `pdf_oxide` fuzz bugs, and keep current PDF extraction behavior as close as possible by moving the small set of compatibility behaviors we still care about into our own `src/pdf/` code.

## What Changes

- Remove the `vendor/pdf_oxide` directory and both `[patch.crates-io]` overrides (in `Cargo.toml` and `fuzz/Cargo.toml`), keeping `pdf_oxide = { version = "=0.3.81", features = ["jpeg2000", "rendering"] }` resolved directly from crates.io and refreshing both `Cargo.lock` and `fuzz/Cargo.lock`.
- Remove Docker build references to `vendor/pdf_oxide` (`Dockerfile.api`, `Dockerfile.extractor`, `docs/ci-workflows.md`) and its `.gitignore` entry.
- Reproduce three extraction behaviors in our own `src/pdf/` code using public `pdf_oxide` APIs instead of crate source patches:
  - Per-span emphasis boundaries and character font sizes (style runs) when grouping `extract_text_lines` output.
  - Decimal reconstruction for split integer/cents digit boxes.
  - Historical object-reference ordering for encrypted flat page trees with an indirect `/Kids` array.
- Accept upstream `pdf_oxide` behavior without emulation for synthetic stroke-bold detection, the TrueType cmap family fallback for U+FFFD-mapped glyphs, and the general-vs-images-only content parser fallback during image extraction; review and update affected test assertions, goldens, and manual Markdown examples only where output actually changes.
- Drop synthetic-bold test coverage: delete `tests/pdf_bold_formatting.rs`, remove only the three `page_two_bold` `<strong>`/`**` assertions from the `feed_api` cache test (retaining its cache, heading, RSS, and export checks), keep `tests/fixtures/pdf-bold-formatting/dark-enlighteners-feudalism-again.pdf` on disk for those remaining tests, and regenerate its extraction goldens after review.
- Omit upstream `pdf_oxide` panics in fuzzing by wrapping `extract_pdf` in `std::panic::catch_unwind` inside `fuzz/fuzz_targets/pdf_bytes.rs`.
- Bump `EXTRACTION_PIPELINE_REVISION` from 58 to 59 and update the hardcoded `pdf-text-v58:` test strings so cached extractions reprocess under the new engine output.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. Existing `pdf-ingestion` and `dependency-management` requirements remain unchanged (including `Preserve bold and italic PDF styling` for real bold font runs and the cache/page-ordering requirements). `.openspec.yaml` sets `skip_specs: true` because this change moves internal implementation behavior off a patched dependency without changing spec-level requirements.

## Impact

- Cargo manifests (`Cargo.toml`, `fuzz/Cargo.toml`), lockfiles (`Cargo.lock`, `fuzz/Cargo.lock`), and deletion of `vendor/pdf_oxide/`.
- Dockerfiles (`Dockerfile.api`, `Dockerfile.extractor`), `.gitignore`, and `docs/ci-workflows.md`.
- PDF extraction modules under `src/pdf/` (`extract.rs`, `layout.rs`, `links.rs` synchronization as needed), plus `src/feed_api.rs` cache test assertions and revision strings.
- Fuzz target `fuzz/fuzz_targets/pdf_bytes.rs`.
- Tests and baselines: removal of `tests/pdf_bold_formatting.rs`, possible updates to direct raw-`pdf_oxide` assertions in `tests/pdf_page_leaks.rs` / `tests/pdf_image_examples.rs`, extraction goldens under `tests/fixtures/golden/extraction/`, and manual examples `docs/examples/pdf-image-extraction/*.md` only if affected.
- Cached PDF content: revision bump to `pdf-text-v59:pdf_oxide:` triggers automatic reprocessing on the next refresh while preserving last-success retention on failure. No database schema or API changes.
