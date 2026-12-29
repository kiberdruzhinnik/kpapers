# Tasks

## 1. Line geometry and body column right edge

- [x] 1.1 Add `right: f32` to `StyledLine` in `src/pdf/layout.rs` (max `word.bbox.x + word.bbox.width` in `text_lines_to_styled_lines`, max of merged lines in `merge_wrapped_title_lines`), update constructors/literals in `src/pdf/test_support.rs`, `src/pdf/layout.rs` tests, and `src/pdf/render.rs` tests, and verify `cargo test --lib pdf` compiles and passes.
- [x] 1.2 Implement `body_right_edge(pages, body_size) -> Option<f32>` in `src/pdf/layout.rs` per design (body-size lines within 5% of `body_size`, width ≥ `20 * body_size`, at least 8 qualifying lines, 90th percentile of their `right` values), and verify unit tests cover both `Some` (column of full-width lines plus narrow page labels) and `None` (fewer than 8 wide lines / sparse synthetic pages) cases via `cargo test --lib body_right`.

## 2. Full-line uppercase continuation rule

- [x] 2.1 Pass `body_right: Option<f32>` through `page_boundary_continues_with_position`, `page_boundary_continues`, and `page_boundary_quote_continues`, add the `full_line_continuation` cue (alphabetic ending after trimming closing delimiters including `]`/`}`, fill ≥ `0.85 * (body_right - previous.left)`, `body_right` present) inside `uppercase_continuation`, and wire `body_right_edge` into `pages_to_text` (`src/pdf/layout.rs`) and `lines_and_images_to_html` / `PageBlockBuilder::process_page` (`src/pdf/render.rs`, computed after `merge_wrapped_title_lines`).
- [x] 2.2 Add unit tests for `page_boundary_continues` with explicit `body_right = Some(550.0)` covering positives (`... вечное проклятие`/`Востока — ...`, `... через превращение]`/`Вашингтона ...`, `... о которых говорил`/`Маск ...`) and negatives (short unpunctuated line `3. Ему нравился вкус колы` before `Даже в периоды ...` with `body_right` derived from wide context lines, period ending, URL/digit ending, mismatched left indent, mismatched size/style, heading candidate, and `body_right = None`), and verify they pass with `cargo test --lib page_boundary`.
- [x] 2.3 Add multi-line page tests through `pages_to_text` (with `normalize_text`) and `lines_and_images_to_html` (and `html_to_markdown`) on pages with enough wide body lines to establish `body_right`, verifying `... проклятие` + `Востока` joins into one paragraph in text, HTML, and Markdown while `3. Ему нравился вкус колы` + `Даже ...` stays separate, and run `cargo test --lib pdf`.

## 3. Real-PDF regression, cache revision, and project checks

- [x] 3.1 Copy the supplied PDF into `tests/fixtures/pdf-page-continuations/` (short kebab-case filename, e.g. `reuters-imagearium-20250513.pdf`) and add `tests/pdf_page_continuations.rs` (modeled on `tests/pdf_page_leaks.rs`, using `kpapers_api::pdf_processing::extract_pdf`) asserting `full_text`, a single `<p>` in `html`, and one paragraph in `markdown` contain `поглотило вечное проклятие Востока — вечная варварская угроза`, and verify with `cargo test --test pdf_page_continuations`.
- [x] 3.2 Increment `EXTRACTION_PIPELINE_REVISION` in `src/pdf/extract.rs` from 56 to 57, update the pinned `pdf-text-v56:...` cache-key assertion in `src/pdf/extract.rs` (around line 308) to `pdf-text-v57`, and verify with `cargo test --lib extract`.
- [ ] 3.3 Run `cargo fmt --all -- --check`, `cargo clippy --all-targets --locked`, and `cargo test --all-targets --locked` and confirm they pass with no existing PDF extraction regressions.

## Workflow follow-up

- Archive the change after implementation and review; the ADDED delta in `specs/pdf-ingestion/spec.md` does not conflict with archiving `join-pdf-conditional-page-continuations` in either order.
