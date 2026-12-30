# Design

## Context

The workspace and fuzz manifests pin `pdf_oxide = "=0.3.81"` with features `["jpeg2000", "rendering"]` and redirect crates.io through `[patch.crates-io]` to `vendor/pdf_oxide`. Comparing `vendor/pdf_oxide` against the published crates.io 0.3.81 package shows only two source files with meaningful differences (`src/document.rs` and `src/extractors/text.rs`); `Cargo.toml` changes are packaging/machete/bench metadata and `src/python.rs` is whitespace-only.

The vendor source delta consists of:
1. `document.rs`: `extract_text_lines_inner` calls `page_words(..., false)` so line words stay split at span seams (`merge_span_seams = false`).
2. `document.rs`: `entry_kids` sorts indirect `/Kids` refs by `(id, gen)` when `is_encrypted()`, `/Kids` itself is an indirect reference, `Count` equals the array length, and every child is a reference.
3. `document.rs`: image extraction runs `parse_content_stream` first and falls back to `parse_content_stream_images_only`, catching `Do` operators adjacent to text operators (e.g. `ET/Im0 Do`).
4. `text.rs`: synthetic bold from `render_mode` 2 or 6 with `0 < line_width / font_size <= 0.04`, plus `SetLineWidth` tracking in the text extractor state stack.
5. `text.rs`: TrueType cmap family fallback on Identity fonts with `/ToUnicode` and no usable embedded TrueType cmap, plus relaxed subset fallback when `ToUnicode` maps a glyph to `U+FFFD`.
6. `text.rs`: decimal reconstruction merging adjacent digit spans into `left.right` when sizes match within 0.85 ratio, gap is `0.4..1.3` em, the right text is 1–2 ASCII digits, both texts are all digits, and no ink boxes intersect the gap.

Original vendor fuzz crash fixes (UTF-8 object header slicing and malformed CMap UTF-8 slicing) were already retired on 0.3.81 because upstream fixed both natively. App-level guards `validate_page_tree_root` (`src/pdf/extract.rs`) and `repair_wrapped_urls` (`src/pdf/links.rs`) already live outside vendor.

Vanilla baseline failures were the cache test’s synthetic-bold assertion, the standalone bold fixture, extraction goldens, the Russian List wrapped URL assertion, and the raw page-index assertion for Evangelie. Both malformed-PDF regression tests passed. The baseline image test was rerun against vanilla using a separate build output after the original test launch was interrupted.

Public upstream APIs verified for adapters: `document.is_encrypted()`, `document.catalog()`, `document.resolve_object`, `ObjectRef { pub id, pub gen }`, `document.get_page_content_data`, `TextLine { pub words, pub bbox, pub text }`, `Word` (= `TextBlock`) with public fields (`chars: Vec<TextChar>`, `text`, `bbox`, `avg_font_size`, `is_bold`, `is_italic`, etc.), and `TextChar { pub char, pub bbox, pub font_size, pub font_weight, pub is_italic, ... }`.

## Goals / Non-Goals

**Goals:**
- Resolve `pdf_oxide` strictly from crates.io at `=0.3.81` with zero local source patches and no `vendor/` tree, with both lockfiles current under `scripts/check-cargo-freshness.sh`.
- Preserve span-level emphasis runs, decimal reconstruction, and encrypted flat-`/Kids` page order using public `pdf_oxide` APIs in `src/pdf/`, so existing `pdf-ingestion` requirements remain true.
- Omit upstream `pdf_oxide` panics during fuzzing without disabling testing of our own extraction wrapper.
- Bump `EXTRACTION_PIPELINE_REVISION` to 59 so cached content refreshes cleanly.

**Non-Goals:**
- Upgrading `pdf_oxide` beyond 0.3.81 or loosening the `=0.3.81` pin to a caret range (defer any version bump to a separate change).
- Emulating synthetic stroke-bold, TrueType cmap family glyph recovery, or a custom PDF image XObject parser/decoder in `src/pdf/`.
- Relaxing `Preserve bold and italic PDF styling` or other `pdf-ingestion` requirements (synthetic-bold test coverage is removed, spec wording stays).
- Modifying historical archived OpenSpec changes or patches under `openspec/changes/archive/`.

## Decisions

### Unvendor and pin `=0.3.81` from crates.io

Remove `[patch.crates-io]` from `Cargo.toml` and `fuzz/Cargo.toml`, delete `vendor/pdf_oxide/`, and regenerate both `Cargo.lock` and `fuzz/Cargo.lock` (without `--locked` once to update, then verify with `./scripts/check-cargo-freshness.sh` and `--locked` builds). Keep `zune-jpeg = "=0.5.15"` untouched so JPEG inline-image bytes do not change from decoder drift.

Remove `COPY vendor/pdf_oxide ./vendor/pdf_oxide` from `Dockerfile.api` and `Dockerfile.extractor`, remove `/vendor/pdf_oxide/Cargo.lock` from `.gitignore`, and update the Docker build description in `docs/ci-workflows.md`.

Alternative considered: move to `0.3.82` or caret `"0.3"` at the same time. Rejected because mixing an upstream version upgrade into unvendoring obscures which differences come from removed patches versus upstream changes, and caret ranges can silently pull future extraction changes through the freshness gate.

### Measure vanilla drift before writing adapters or touching goldens

First switch the manifests to crates.io 0.3.81 and run the full test suite (`cargo test --locked --all-targets --no-fail-fast`, excluding `pdf_bold_formatting` after its removal) to record which failures actually occur on the 11 fixture PDFs. Write adapters and targeted unit tests independently of goldens; only review and update goldens, `docs/examples/pdf-image-extraction/*.md`, or raw `pdf_oxide` assertions after adapters are in place, so we do not bake away differences that the adapters were meant to prevent.

### Style-run splitting in `text_lines_to_styled_lines` without disturbing link repair geometry

Vanilla `extract_text_lines` merges abutting words across span seams (`merge_span_seams = true`), but each `Word` still carries `chars: Vec<TextChar>` with per-character `font_weight`, `is_italic`, `font_size`, and `bbox`.

In `src/pdf/layout.rs` (`text_lines_to_styled_lines`), build `StyledRun`s from contiguous character style runs inside each `word.chars` (grouping by bold derived from `font_weight == FontWeight::Bold` — falling back to `word.is_bold` only when `word.chars` is empty — and `is_italic`), rather than one `StyledRun` per `Word`. Insert space runs between adjacent segments using `should_insert_word_space` on char bbox gaps (and existing closed-quote handling), keeping existing space bold/italic combination semantics. Derive `StyledLine.size` from run character font sizes (max, matching prior `avg_font_size` max over span-words) instead of the merged word's weighted-average size.

Text consistency rule: derive segment text from `word.text` character slices aligned with `word.chars` (or concatenate `TextChar.char` and verify equality with `word.text`), falling back to `word.text` with `word.is_bold`/`word.is_italic` whenever `chars` does not cleanly align with `text`. This protects URL text rewritten by `repair_wrapped_urls`, which updates `word.text` and drains `line.words` but does not rewrite `word.chars` or `line.text`. Also update `links.rs` (`replace_words` and its caller's word drain) to keep `word.chars` and `line.text` in sync with `word.text`/`words` so `TextLine` invariants hold for downstream consumers.

Run URL repair on upstream lines before building styled runs. If word-box matching fails, use character boxes to identify a merged word spanning the annotation boundary. Split it in the candidate view and retain only the repaired lines after the visible text and annotation target pass the existing URL checks.

Alternative considered: call `extract_spans_with_reading_order` and build all `TextLine`s ourselves. Rejected because reimplementing `pdf_oxide`'s line clustering and rotated-run handling in our code is far more code and higher risk than splitting char runs inside existing lines.

### Decimal rejoining on `Vec<TextLine>` before URL repair

Add a small pass over `Vec<TextLine>` in `src/pdf/` called in `extract_pdf_page` immediately after `document.extract_text_lines(page_index)` (before `repair_wrapped_urls`):
- Check adjacent words on a line (and optionally consecutive digit words separated only by whitespace-free bboxes) for: both `word.text` non-empty and all ASCII digits, font size ratio `min/max >= 0.85`, right text length 1–2, horizontal gap `gap > 0.4 * size` and `gap < 1.3 * size` using `avg_font_size`, and no other word's bbox on the line intersecting the interior of the gap band (using char/word bboxes as an ink proxy instead of vendor's private `ink_boxes`).
- Merge into the left word: `text = format!("{}.{}", left.text, right.text)`, `bbox` widened to cover both words, `avg_font_size` recomputed (or kept as left size), and `chars` rebuilt/extended with a separator `TextChar` (cloning a neighboring char's font metadata and interpolating the bbox) so downstream style-run extraction sees matching `chars` and `text`. Drain the absorbed right word.

Unit-test the pass directly with `TextLine`/`Word`/`TextChar` values (using patterns from `src/pdf/test_support.rs`), covering positive merge, subscript-width rejection (>1.3 em), size mismatch rejection, and intervening-ink rejection. Verify against the Russian List goldens.

### Narrow encrypted `/Kids` page-order adapter in `extract_pdf`

Add a helper in `src/pdf/extract.rs` that computes a page-index permutation only when `document.is_encrypted()` and the root page tree matches the vendor guard conditions:
- Resolve `catalog()` -> `/Pages` dict via `document.resolve_object`.
- Require `Pages["Kids"]` itself to be an indirect reference (`Object::Reference`), resolve it via `resolve_object` to an array whose length equals integer `Count`, and require every entry to be an indirect reference.
- Compute the sorted order of the root `/Kids` refs by `(r.id, r.gen)` and map each sorted position back to its original array position `page_index` (for flat page trees, upstream's page index corresponds to position in the unpatched root `/Kids` array).
- Apply the permutation once to the extracted `pages: Vec<Vec<StyledLine>>` and `page_images: Vec<Vec<PositionedImage>>` vectors after the per-page extraction loop (each `extract_pdf_page` call stays parameterized by upstream `page_index`, preserving page-local coordinates and link/image alignment).

In `tests/pdf_page_leaks.rs`, the direct assertions at lines 12–33 that call `document.extract_text_lines` and index `page_summaries[3]` bypass our pipeline; update them to either exercise our page-order/extraction entry point or assert the promo page's presence and image count without hardcoding an upstream page index that only held under vendor sorting, while keeping all `extract_pdf` assertions intact.

### Accept upstream image parser and cmap fallback

Do not emulate the image content-parser fallback or the TrueType cmap fallback. If `extract_images` or font decoding differences show up in `pdf_page_leaks` / `pdf_image_examples` raw `document.extract_images` assertions or extraction goldens / manual Markdown examples, review the actual difference (confirm images/text are plausibly rendered and no regression in ad-logo filtering or chart placement occurs) and update only the affected assertions/goldens. Note `extract_images` misses on mixed pages may not trigger our `images.is_empty()` vector-rasterization fallback; record that trade-off explicitly rather than hiding it with custom image parsing.

### Synthetic-bold test removal and goldens

- Delete `tests/pdf_bold_formatting.rs` only; keep `tests/fixtures/pdf-bold-formatting/dark-enlighteners-feudalism-again.pdf` because `src/feed_api.rs` and `tests/extraction_golden.rs` still use it (`extraction_manifest_covers_every_fixture_pdf` requires every fixture PDF to stay listed in `FIXTURES`).
- In `src/feed_api.rs` (`pdf_oxide_cache_reprocesses_old_engine_fingerprints_and_keeps_last_success_on_failure`), remove the three `<strong>`/`**` assertions for `page_two_bold` (HTML, RSS, Markdown at lines 796, 851, 871). Keep `reference_text.contains(page_two_bold)`, the normal-text non-bold checks, `<h2>`/heading-hierarchy assertions, RSS content checks, and ZIP export checks (adjust heading expectations only if reviewed vanilla output changes hierarchy and still satisfies `pdf-ingestion` heading rules).
- Regenerate/update the extraction goldens under `tests/fixtures/golden/extraction/pdf-bold-formatting/dark-enlighteners-feudalism-again/` and any other fixture goldens with residual upstream diffs, inspecting `extracted.txt`, `sanitized.html`, and `markdown.md` diffs before accepting.
- Confirm `pdf-ingestion` "Preserve bold and italic PDF styling" scenarios (bold runs, italic runs, bold inside italic paragraph, bold word in regular prose) have unit coverage in `src/pdf/` using font-bold/`TextChar.font_weight` inputs rather than synthetic stroke-bold; add/adjust focused unit tests there if a scenario's only coverage lived in the deleted integration file. No spec edit.

### Fuzz panic guard in `pdf_bytes` only

Run fuzz smoke in GitHub Actions.

In `fuzz/fuzz_targets/pdf_bytes.rs`, wrap the `pdf_processing::extract_pdf(data, MAX_PDF_BYTES)` call in `std::panic::catch_unwind` (result discarded either way, matching existing `let _ = ...`). Keep the panic guard in the fuzz target only — production `extract_pdf` behavior and `*_does_not_panic` regression tests stay unchanged. Keep existing fuzz targets list in `scripts/fuzz-smoke.sh` unchanged (`pdf_bytes` and `untrusted_inputs`). Default panic messages to stderr are acceptable unless they interfere with fuzzing, in which case a scoped thread-local quiet hook may be added in the fuzz target.

Known limitation (accepted): `catch_unwind` does not catch upstream parser hangs (`-timeout=5`) or OOM aborts (`-rss_limit_mb=1024`); if those appear in fuzz smoke runs, report them rather than silently patching `pdf_oxide` or disabling CI checks without approval.

### Pipeline revision bump

Bump `EXTRACTION_PIPELINE_REVISION` from 58 to 59 in `src/pdf/extract.rs` and update the `pdf-text-v58:` literals in `src/pdf/extract.rs` and `src/feed_api.rs` (2 occurrences) to `pdf-text-v59:`. `metadata.txt` goldens store only `page_count` and need no revision edit.

## Risks / Trade-offs

- [Losing synthetic stroke-bold changes published formatting on documents that rely on stroke for emphasis] → Accepted explicitly by the user; real font-bold and italic still map to `<strong>`/`<em>` via style-run adapters; unit tests preserve tag-rendering guarantees.
- [Char-style splitting drifts from `word.text` on rewritten URLs or merged words] → Derive text slices defensively with fallback to `word.text` when `chars` diverge, and keep `links.rs` and decimal merging updating `word.chars` alongside `word.text`; cover with unit tests exercising `repair_wrapped_urls` output through `extract_pdf_page`.
- [Encrypted `/Kids` mapping assumes upstream page index order matches unpatched root `/Kids` array order] → Restrict strictly to the vendor guard's flat-tree conditions and verify on all encrypted fixtures (7 of 11 fixture PDFs are encrypted) via `pdf_page_leaks`, `snmi_publication_metadata`, `pdf_page_continuations`, and `extraction_golden`.
- [Upstream image parser misses an embedded image in a mixed-image page] → Accepted for upstream fidelity; review image diffs in `extraction_golden` / `pdf_image_examples` before regenerating any goldens.
- [Decimal post-pass approximation of `ink_boxes` misses non-text ink or merges subscripts] → Conservative guards (gap bounds, size ratio, digit lengths, intervening word/char bboxes) plus unit tests and Russian List golden comparison.
- [Future `cargo update` inside `=0.3.81` changes transitive crates and JPEG/render bytes] → Run `scripts/check-cargo-freshness.sh` on the current stable toolchain as required by the repo, pin nothing extra unless a real golden diff requires it (and if so, call it out for review).

## Migration Plan

1. Implement unvendoring and manifest/lock/Docker updates, measure vanilla failures, then add adapters and unit tests, test/baseline updates, fuzz guard, and revision 59 bump in one coherent branch.
2. Cached entries automatically reprocess on next refresh because cache keys embed `pdf-text-v59:pdf_oxide:`; if reprocessing fails for a document, existing cache/last-success retention behavior keeps the previous content.
3. Rollback is a clean revert of the change commit restoring `vendor/pdf_oxide`, `[patch.crates-io]` sections, lockfiles, Dockerfile lines, `pdf_bold_formatting.rs`, and revision 58. No database migration or operator action is involved.
