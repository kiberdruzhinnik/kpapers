# Tasks

## 1. Switch to unpatched crates.io `pdf_oxide` 0.3.81

- [x] 1.1 Remove `[patch.crates-io]` from `Cargo.toml` and `fuzz/Cargo.toml` while keeping `version = "=0.3.81"` and features `["jpeg2000", "rendering"]`, and regenerate both `Cargo.lock` and `fuzz/Cargo.lock` (without `--locked` once, then locked); verify `cargo tree --locked -i pdf_oxide` and `cargo tree --manifest-path fuzz/Cargo.toml --locked -i pdf_oxide` show crates.io source with checksum and `./scripts/check-cargo-freshness.sh` passes.
- [x] 1.2 Delete `vendor/pdf_oxide/`, remove `COPY vendor/pdf_oxide` lines from `Dockerfile.api` and `Dockerfile.extractor`, remove `/vendor/pdf_oxide/Cargo.lock` from `.gitignore`, and update `docs/ci-workflows.md` so it no longer says the Dockerfiles copy `vendor/pdf_oxide`; verify `grep -rn "vendor/pdf_oxide" Dockerfile* .gitignore docs/ scripts/ .github/ Cargo.toml fuzz/Cargo.toml` returns no matches.
- [x] 1.3 Run `cargo test --locked --all-targets --no-fail-fast` against vanilla 0.3.81 to record the exact baseline failure list (expected `pdf_bold_formatting`, the `feed_api` cache test's `page_two_bold` `<strong>` assertion, and any golden/page-order/image raw-assertion diffs); verify only `pdf_oxide`-behavior failures remain and save the failure list for comparing against post-adapter diffs.

## 2. Style-run splitting adapter and line-text consistency

- [x] 2.1 Update `src/pdf/links.rs` (`replace_words` and the caller's word drain) to keep `word.chars` and `line.text` synchronized with edited `word.text` and `line.words`, and add a unit test running `repair_wrapped_urls` on a synthetic multi-word URL line pair asserting emitted `word.text` and `word.chars` agree, including when a word straddles the annotation edge; verify with `cargo test --locked --lib pdf::links`.
- [x] 2.2 Update `text_lines_to_styled_lines` in `src/pdf/layout.rs` to build `StyledRun`s from contiguous `word.chars` style runs (`font_weight == FontWeight::Bold`, `is_italic`), insert space runs from char bbox gaps using `should_insert_word_space`, and compute `StyledLine.size` from character font sizes, falling back to `word.text`/`word.is_bold`/`word.is_italic` whenever `word.chars` is empty or does not match `word.text`; add unit tests for bold+regular runs merged into one `Word`, bold-italic runs, and stale-`chars` fallback, and verify `cargo test --locked --lib pdf::` passes.

## 3. Decimal rejoining adapter

- [x] 3.1 Add a conservative decimal rejoining pass in `src/pdf/` called on `Vec<TextLine>` in `extract_pdf_page` immediately after `document.extract_text_lines` and before `repair_wrapped_urls` (adjacent all-digit texts, font size ratio >= 0.85, right length 1–2, gap `0.4..1.3` em, no intervening word bbox inside the gap band), updating merged `word.text`, `word.bbox`, and `word.chars` consistently; add unit tests covering a valid split decimal merge, >1.3 em subscript rejection, size mismatch rejection, non-digit rejection, and intervening-ink rejection, and verify focused tests and `cargo test --locked --lib` pass.

## 4. Encrypted flat `/Kids` page-order adapter

- [x] 4.1 Add a pure page-permutation helper plus root `/Pages` `/Kids` resolution wrapper in `src/pdf/extract.rs` gated on `document.is_encrypted()`, `/Kids` being an indirect reference, `Count` matching array length, and all-ref entries, then apply the permutation to `pages` and `page_images` after the per-page extraction loop; add unit tests for the sorted-ref-to-original-index permutation (already sorted, reversed object IDs, nested Kids skipped by guard) and verify with `cargo test --locked --lib pdf::extract`.
- [x] 4.2 Update the direct raw-`pdf_oxide` page-index assertions in `tests/pdf_page_leaks.rs` (lines 12–33 that bypass our pipeline) so they verify page order through our extraction/page-order helper without weakening promo-removal, image-count, or page-label checks; verify `cargo test --locked --test pdf_page_leaks --test snmi_publication_metadata --test pdf_page_continuations` passes (or record any residual non-page-order diffs for group 5).

## 5. Synthetic-bold test cleanup, cache revision, and reviewed baselines

- [x] 5.1 Delete `tests/pdf_bold_formatting.rs` (keeping `tests/fixtures/pdf-bold-formatting/dark-enlighteners-feudalism-again.pdf` on disk for `extraction_golden.rs` and `src/feed_api.rs`) and remove only the three `page_two_bold` `<strong>`/`**` assertions in `src/feed_api.rs` (HTML, RSS, Markdown), keeping text-presence, non-bold normal text, heading hierarchy, RSS, and ZIP export assertions; verify those retained assertions pass via `cargo test --locked --lib feed_api::tests::pdf_oxide_cache_reprocesses` (adjusting heading assertions only if reviewed vanilla output changes hierarchy while satisfying `pdf-ingestion` rules).
- [x] 5.2 Check unit coverage in `src/pdf/` for the `pdf-ingestion` "Preserve bold and italic PDF styling" scenarios (bold run -> `<strong>`, italic run -> `<em>`, both -> nested tags, bold run inside italic paragraph, bold word inside regular prose, adjacent bold merge, literal investment disclaimer) using font-bold/`TextChar.font_weight` inputs rather than stroke-bold, and add focused unit tests for any scenario previously covered only by the deleted file; verify `cargo test --locked --lib` passes and no OpenSpec spec file was modified.
- [x] 5.3 Bump `EXTRACTION_PIPELINE_REVISION` from 58 to 59 in `src/pdf/extract.rs` and update the hardcoded `pdf-text-v58:` strings in `src/pdf/extract.rs` and `src/feed_api.rs` to `pdf-text-v59:`; verify `cargo test --locked --lib` passes.
- [x] 5.4 Compare remaining `cargo test --locked --all-targets --no-fail-fast` failures with the 1.3 baseline: for residual upstream image-parser, cmap glyph (e.g. Old Money FAQ U+FFFD), or spacing/bold diffs, inspect the actual text/HTML/Markdown diffs to confirm they are acceptable, then update only affected goldens under `tests/fixtures/golden/extraction/`, manual examples under `docs/examples/pdf-image-extraction/` (if diffs exist), or raw `document.extract_images` assertions in `tests/pdf_image_examples.rs`; verify `cargo test --locked --all-targets --no-fail-fast` passes in full and `tests/extraction_golden.rs` still lists all 11 fixture PDFs.

## 6. Fuzz panic guard and full quality gates

- [x] 6.1 Wrap the `pdf_processing::extract_pdf(data, MAX_PDF_BYTES)` call in `std::panic::catch_unwind` inside `fuzz/fuzz_targets/pdf_bytes.rs` (leaving production `extract_pdf` and the `*_does_not_panic` tests unchanged), and verify with `cargo clippy --manifest-path fuzz/Cargo.toml --all-targets --locked -- -D warnings` plus a fuzz smoke run in GitHub Actions.
- [x] 6.2 Run `./scripts/check-rust.sh` end to end and verify it passes (freshness, `cargo fmt --all` and fuzz fmt checks, `cargo machete --with-metadata`, app and fuzz clippy, and `cargo test --all-targets --locked`), and if Docker is available locally run a build (or static context check) confirming `Dockerfile.api` and `Dockerfile.extractor` build without the vendor directory.

## Workflow follow-up

- Have a reviewer confirm the reviewed golden/manual-example diffs before merging.
- After review requirements are satisfied, archive the change with OpenSpec and verify the archive result (no spec sync expected because `skip_specs: true`).
