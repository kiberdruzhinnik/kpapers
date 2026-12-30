# Design

## Context

`page_boundary_continues_with_position` in `src/pdf/layout.rs` is the single shared decision point for cross-page joins: `pages_to_text` calls it to pick `\n` vs `\n\n` (which `normalize_text` turns into spaces vs paragraph breaks), and `PageBlockBuilder` in `src/pdf/render.rs` calls it (via `page_boundary_continues` and `page_boundary_quote_continues`) to decide whether to flush the current `<p>`. Both run after cleanup (page labels, ad pages, and promo blocks are stripped in `finalize_pages_with_images`).

`StyledLine` currently records `runs`, `size`, `gap_before`, `left`, `y`, and `quote_member` — it does not record the line's right edge. In the reported PDF (and the other Skladchik-style exports) all body lines share `left = 85.1`, there is no first-line indent, text is ragged-right, and new paragraphs can begin at either the normal top margin (`y ≈ 59.7`) or one paragraph gap lower (`y ≈ 92.0`). So `left` and top-of-page `y` cannot separate continuations from new paragraphs there.

Measured over 10 local PDFs (8 repo fixtures, the Dec 29 Skladchik PDF, and the attached Reuters PDF), every true full-line uppercase continuation had a previous-line fill of 86–100% of the column measure, whereas non-continuations at the same left alignment filled only 34–48%.

## Goals / Non-Goals

**Goals:**
- Join uppercase-starting page continuations after full-width, unpunctuated lines without adding per-word exceptions.
- Keep one shared predicate and one body-column estimate used identically by plain text, HTML, and Markdown.
- Avoid changing outcomes on sparse documents, tiny synthetic test pages, or short paragraph-final/list-item lines.

**Non-Goals:**
- Removing existing lexical or orthographic continuation cues (`группы`, `бояться`, `если`, genitive modifiers, name chains, quotes, abbreviations).
- Full Russian morphological or syntactic parsing (e.g., POS/case government via hunspell).
- Multi-column layout re-segmentation; the rule assumes a single dominant body text measure, consistent with the existing predicate.
- Archiving the separate completed change `join-pdf-conditional-page-continuations`.

## Decisions

### 1. Store line right edge on `StyledLine` and estimate a guarded `body_right`
- Add `right: f32` to `StyledLine`, populated in `text_lines_to_styled_lines` as the maximum `word.bbox.x + word.bbox.width` over included words. Keep `right` consistent in `merge_wrapped_title_lines` (merged line takes the max right of merged lines).
- Add `body_right_edge(pages: &[Vec<StyledLine>], body_size: f32) -> Option<f32>` next to `body_text_size`:
  - Consider non-empty lines with font size within 5% of `body_size` and width (`right - left`) of at least `20.0 * body_size` (excludes page numbers, timestamps, bullets, and narrow fragments).
  - Return `None` unless at least 8 qualifying lines exist across the document (or the predicate's caller supplies `body_right` explicitly in unit tests).
  - Otherwise return the 90th percentile of those lines' `right` values, robust to a rare protruding heading or footer.
- Rationale: `None` on sparse pages/documents prevents a lone short line from defining its own column right edge and filling 100% of it (which would otherwise false-join tiny 2-line documents like `... Пушкин` / `Но началась...`). Alternatives considered: raw max right edge (sensitive to outliers and sparse pages) and page media-box width minus fixed margin (couples layout predicate to PDF page geometry rather than text measure).

### 2. Add a full-line layout cue inside the existing `uppercase_continuation` branch
In `page_boundary_continues_with_position`, pass `body_right: Option<f32>` through `page_boundary_continues` and `page_boundary_quote_continues` (both `Option<f32>` is `Copy`). Add `full_line_continuation` as an additional `||` alternative inside the existing `uppercase_continuation` boolean group (`continuation_char` uppercase && (...)):

- `body_right` is `Some(right_edge)` and `right_edge > previous.left`;
- after trimming whitespace and closing delimiters (`"` `'` `»` `”` `’` `)` `]` `}`), the last character of `previous_end` is `char::is_alphabetic()` — this rejects sentence-ending punctuation, digits/URLs (e.g. `.../172225`), and bare bullets;
- line fill `(previous.right - previous.left) >= 0.85 * (right_edge - previous.left)`.

Placing it inside `uppercase_continuation` reuses all existing guards unchanged: sentence-ending punctuation check at entry, `is_heading_candidate(previous)` rejection, `is_heading_candidate(next)` rejection, `similar_size`, `matching_style`, and `compatible_position` (`|previous.left - next.left| <= previous.size * 0.5`). The 0.85 threshold sits between observed true continuations (≥ 0.86) and non-continuations (≤ 0.48). Existing lexical cues remain untouched, so cases that pass today do not depend on line fill.

Call sites to wire `body_right`:
- `pages_to_text` (`src/pdf/layout.rs`): compute `let body_right = body_right_edge(pages, body_size);` once and pass it.
- `lines_and_images_to_html` (`src/pdf/render.rs`): compute `body_right` once on `grouped_pages` after `merge_wrapped_title_lines`, pass into `PageBlockBuilder::process_page`, and use in its `page_boundary_quote_continues` / `page_boundary_continues` calls.

### 3. Test strategy
- Unit tests for `page_boundary_continues` with explicit `body_right = Some(550.0)` covering the three positive Russian pairs (`проклятие`/`Востока`, `превращение]`/`Вашингтона`, `говорил`/`Маск`) and negatives (short unpunctuated list item like `3. Ему нравился вкус колы`, sentence-ending period, digit/URL ending, indented next line, mismatched size/style, heading candidate, `body_right = None`).
- End-to-end tests through `pages_to_text` and `lines_and_images_to_html` on multi-line pages that include enough wide body lines to establish `body_right` (so `Some` estimation is exercised, not only explicit injection).
- Real-PDF regression test (modeled on `tests/pdf_page_leaks.rs`, using `kpapers_api::pdf_processing::extract_pdf`): commit the supplied 164 KB PDF under `tests/fixtures/pdf-page-continuations/` and assert the phrase `поглотило вечное проклятие Востока — вечная варварская угроза` appears within one paragraph in `full_text`, `html` (single `<p>`), and `markdown`, with no new cross-page paragraph merges regressing existing tests.
- Update `src/pdf/test_support.rs` constructors (`line` computes an approximate `right` from text length and font size) and literal `StyledLine { .. }` initializers in tests for the new field and updated predicate signatures.

### 4. Bump extraction cache revision
Increment `EXTRACTION_PIPELINE_REVISION` in `src/pdf/extract.rs` from 56 to 57 so cached source PDFs re-extract on the next refresh and update published HTML, Markdown, and RSS content through the normal cache flow.

## Risks / Trade-offs

- [A ragged-right paragraph-final line reaches ≥85% of the column width without ending punctuation] → Mitigated by requiring alphabetic ending (excludes digits/symbols), uppercase next start, heading checks, matching style/size/left alignment, and by observed 48% vs 86% separation in local fixtures; retain short-line negative regression tests.
- [Column right-edge estimate skewed by unusual layouts or insufficient wide lines] → Mitigated by body-size filtering, minimum width and minimum count guards (`None` disables the new cue conservatively), and a 90th percentile rather than max.
- [Archive ordering with the unarchived `join-pdf-conditional-page-continuations` change] → Mitigated by using an ADDED requirement in `specs/pdf-ingestion/spec.md` instead of MODIFIED on the same long requirement block, so both deltas apply cleanly in either archive order.
