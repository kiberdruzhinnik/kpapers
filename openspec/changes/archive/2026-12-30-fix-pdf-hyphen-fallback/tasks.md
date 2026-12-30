# Tasks

## 1. Conservative line-wrap hyphen classifier

- [x] 1.1 Update hyphen classification in `src/pdf/layout.rs` so discretionary removal happens only when both fragments are non-empty Russian words and the loaded dictionary confirms the joined form while rejecting the hyphenated form; make all guard failures (digits, non-Cyrillic stems, mixed script, empty fragments, unavailable dictionary, unrecognized or ambiguous forms) resolve to preserve. Verify with focused unit tests including `discretionary_line_hyphen("18-", "летняя") == false`, `("PDF-", "файл") == false`, `("frozen-", "thawed") == false`, and `("пристрасти-", "лись") == true`.
- [x] 1.2 Update existing assertions in `src/pdf/layout.rs` that expect non-Russian or unclassified fragments to be treated as discretionary (around `russian_lexicon_classifies_only_confirmed_discretionary_hyphens`), and add `finalize_pages` (`full_text` and `html`) plus `pages_to_text` / `lines_to_html` tests for `18-` + `летняя` → `18-летняя`, `PDF-` + `файл` → `PDF-файл`, and unrecognized Cyrillic pairs on both same-page visual lines and adjacent-page boundaries. Verify with `cargo test --lib pdf::` (or the crate's layout test filter) passing.
- [x] 1.3 Bump `EXTRACTION_PIPELINE_REVISION` in `src/pdf/extract.rs` from `56` to `57` and update `cache_fingerprint_contains_pdf_oxide_and_processing_revision` in `src/pdf/extract.rs` (around line 305) to expect `pdf-text-v57:pdf_oxide:...`. Verify with `cargo test cache_fingerprint` passing.

## 2. End-to-end verification (GitHub Actions CI per user instruction; no local test runs)

- [x] 2.1 Verify the PR's GitHub Actions `Rust checks` job (`./scripts/check-rust.sh`, which runs `cargo fmt --all -- --check`, `cargo clippy --all-targets --locked`, and `cargo test --all-targets --locked`) passes. Local `cargo fmt --all -- --check` already passes.
- [x] 2.2 Verify in GitHub Actions CI that `tests/pdf_hyphen_reconstruction.rs` extracts the reported PDF (`tests/fixtures/pdf-hyphen-reconstruction/20250514-khrustalny-drakon.pdf`) and confirms the Markdown contains `18-летняя` and does not contain `18летняя` (equivalent to the `kpapers-extract` Markdown output path).

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
