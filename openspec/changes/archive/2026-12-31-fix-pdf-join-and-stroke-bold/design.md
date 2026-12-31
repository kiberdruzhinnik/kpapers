# Design

## Context

See `proposal.md` — Why for the observed failures. Both supplied PDFs are ABBYY FineReader OCR exports whose font subsets split symbols (`-`, `?`) into separate subset fonts (`BCDIEE+Calibri-LightItalic` for `-` vs `BCDHEE+Calibri-LightItalic` for letters) and encode genuinely bold emphasis on `Calibri-Light` via fill-and-stroke (`2 Tr`, `0.42857 w` at 15 pt) rather than a bold font face.

Verified facts from native runs of Go HEAD with `pdf_oxide` 0.3.82 and from rendering pages with `pdftoppm`:

- PDF 1 page 3: `TextLine` words include separate words `"материален?"` (x=85.1, right=173.4) and `"-"` (x=176.8), followed by `но, ...` on a new line ~35.2 pt lower (normal line pitch ~20.3 pt; `largeGapStartsParagraph` threshold is `1.8 * 15 = 27 pt`).
- `textLinesToStyledLines` currently calls `suppressWordBoundarySpace`, which suppresses space before any line hyphen, so `StyledLine.Text()` becomes `...материален?-` even though `?` and `-` are separate words. Then `hyphenatedLineContinuation` (`hunspell.go:117`) returns `true` (trailing `-`, lowercase `н`), which suppresses the paragraph break in `processLine` (`render.go:566-567`) and makes `pushLineSeparator` (`hunspell.go:152`) return without a space while leaving `-` in place (HTML `<em>...материален?-</em>но,`). Markdown renders this as `_...?-_но`, where `_` cannot close CommonMark emphasis.
- PDF 2 page 7: `RenderMode == 0` covers `А как я могу сравнивать ` and `RenderMode == 2` covers `свой нынешний труд с собственным трудом 30-`, matching the visually bold span in the rendered page. Across all 19 pages of the two PDFs, `RenderMode` is either `0` (regular text) or `2` (634 and 541 chars respectively); every inspected mode-2 span aligns with true bold emphasis.
- `pdf_oxide` Go `Char` and the underlying C `PdfOxideCharRecord` expose `render_mode` and `stroke_color`, **not** stroke/line width. `ExtractStructured` spans also include `render_mode` but no stroke width. `TextChar.RenderMode` is already populated in `bridge_native.go` and stored on `TextChar` in `bridge_layout.go:211`; `FontWeight` on `TextChar` is what `textLinesToStyledLines` groups character runs by (`first.FontWeight == FontWeightBold`).
- Numeric hyphen preservation (`30-` + `летней` → `30-летней`, `18-` + `летняя` → `18-летняя`) already works on HEAD via `discretionaryLineHyphen` returning `false` and `pushLineSeparator` keeping `-` and pushing no space. Cache fingerprint is `pdf-text-v60` in `internal/pdf/extract.go` (both `extractionPipelineRevision = 60` and a literal `"pdf-text-v60:pdf_oxide:"` string).

## Goals / Non-Goals

**Goals:**
- Treat only letter/digit-attached line-ending hyphens as word hyphenation breaks so standalone trailing dashes (`? -`) neither suppress paragraph breaks nor trigger separator-less concatenation.
- Propagate fill-and-stroke (`RenderMode` 2 or 6) runs on font-metadata non-bold faces into the existing per-character `FontWeight` model so run splitting, `<strong>`/`**` rendering, and emphasis-aware continuation predicates all see one consistent style.
- Invalidate cached `pdf-text-v60` extractions via pipeline revision/cache fingerprint bump and add native + pure-Go regression coverage.

**Non-Goals:**
- Changing line-internal `suppressWordBoundarySpace` hyphen spacing or Hunspell dictionary lookup rules (`lexicalLineHyphen`, `discretionaryLineHyphen`, `preserveRussianHyphen`) or numeric/compound hyphen-preserving fallbacks.
- Changing global Markdown italic syntax from `_` to `*`. Once PDF 1's paragraph merge and trailing-dash gluing are removed, its Markdown is `_— Мир ... материален? -_` with a newline after `_`, which is a valid CommonMark closing delimiter; avoiding churn in existing `HTMLToMarkdown` goldens is preferred. Pathological intra-paragraph `<em>foo-</em>bar` sequences remain governed by existing Markdown behavior.
- Parsing raw PDF content streams to recover `w` line widths (would require handling object streams, AES decryption of encrypted PDFs such as PDF 1, and CTM scaling outside `pdf_oxide` just for a guard value).
- Changing `parseStructuredFontStyles` OR-merging semantics or general font-style fallback logic.

## Decisions

### 1. Define word-hyphen eligibility by the character before the line-ending hyphen

Add a small predicate (`isWordHyphenPredecessor(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }`) in `internal/pdf/hunspell.go` and use it in `hyphenatedLineContinuation(previous, next string)`. After trimming trailing whitespace, require a trailing line hyphen (`-`, `‐`, `‑`) and require the character immediately preceding that hyphen rune to satisfy `isWordHyphenPredecessor`. Only then evaluate the existing continuation test (`unicode.IsLower(firstNext) || lexicalLineHyphen(previous, next)`). When this returns `false`, existing normal line/paragraph logic (`processLine` `largeGapStartsParagraph`, `pushLineSeparator` space insertion, and `pagesToText` paragraph separation) runs unchanged.

Leave `suppressWordBoundarySpace` in `layout.go` unchanged. Testing a narrower `isLineHyphen(firstNext)` gate there showed it introduced worse spacing elsewhere (`Randomness)-ибо` → `Randomness) -ибо`, `10%-на` → `10% -на`, and inserting space into `»->` arrows) because intra-line spacing rules cannot distinguish a trailing line-wrap hyphen from an inline dash token.

On PDF 1 page 3, `hyphenatedLineContinuation` becomes `false` for the italic dash line ending `материален?-` → `но, ...` (the space before `-` is already suppressed by the existing intra-line rule, which is harmless inside a closed `<em>` span). `largeGapStartsParagraph` is `true` (gap 35.2 pt > 27 pt, and `largeGapContinuesSentence` is false for trailing `-`), so HTML gets separate `<p><em>— Мир ... материален?-</em></p>` and `<p>но, ...</p>` blocks, `FullText` separates them with `\n\n`, and Markdown emits `_— Мир ... материален?-_` followed by a paragraph break — a valid CommonMark closing `_` and no `?-_но` gluing.

Alternatives considered:
- Requiring `lineHyphenFragments` `ok == true` for `hyphenatedLineContinuation`: rejected because `lineHyphenFragments` scans only letters and would reject numeric stems `18-`/`30-`, breaking required `18-летняя` preservation (letter OR digit is the correct gate).
- Gating only on vertical gap in `processLine`: rejected because `pushLineSeparator` and `pagesToText` also branch on `hyphenatedLineContinuation` (would still glue or mis-handle dash-like endings on normal gaps and in plain text).

### 2. Infer stroke-bold in `buildWord` by setting `TextChar.FontWeight`

In `buildWord` (`internal/pdf/bridge_layout.go`), compute character font weight as `boolFontWeight(style.Bold || character.RenderMode == 2 || character.RenderMode == 6)` when constructing `TextChar`.

Because `TextChar.FontWeight` is already the single source of truth downstream:
- `WordFromChars` sets `word.IsBold = true` for any char with `FontWeightBold` (covers `pushRun(word.Text, ..., word.IsBold, ...)` fallbacks).
- `textLinesToStyledLines` breaks runs on `current.FontWeight != first.FontWeight` and emits `Bold: first.FontWeight == FontWeightBold` per run segment — so mixed merged words with regular + stroked spans split cleanly into regular `<em>`/plain runs and `<strong>` runs without a separate span map.
- `styledRunsHTML` and `appendRuns` merge adjacent same-style runs into one `<strong>` tag, and `HTMLToMarkdown` converts `<strong>` to `**`.
- `isHeadingCandidate` (`fullyBold`), `lowercaseProseContinuation`, and `largeGapContinuesSentence` see the same `run.Bold` used for output.

`RenderMode` 3 and 7 are invisible render modes and already excluded from visible text assembly (`TextChar.IsVisible`); we only test modes `2` and `6` explicitly. If `usedSyntheticChars` triggers inside `buildWord`, existing `syntheticCharacters` fallback keeps `record.Bold || fontStyle.Bold` (conservative; no stroke evidence retained on synthetic replacement chars).

Alternatives considered:
- Matching `ExtractStructured` span-level `render_mode` to words/runs in `textLinesToStyledLines`: rejected as redundant indirection — `TextChar.RenderMode` is already attached to each character in `buildWord`, and span bounding/sequence matching is more fragile than setting per-character `FontWeight` directly.
- Requiring `w` stroke-width ratio `<= 0.04`: faithful to the retired Rust vendor patch, but stroke width is not exposed by the pinned Go binding or C char API; adding a PDF decryption/content-stream interpreter for it is disproportionate to this fix.

### 3. Pipeline revision and cache invalidation

Bump `extractionPipelineRevision` from `60` to `61` and `CacheFingerprint` literal `"pdf-text-v60:pdf_oxide:"` to `"pdf-text-v61:pdf_oxide:"` in `internal/pdf/extract.go`. Update the fingerprint assertions in `internal/pdf/extract_test.go`, `internal/pdf/extract_native_test.go`, and `internal/services/pdf_processor_test.go`. No DB schema migration is required: `cached_content` rows keyed by `ContentFingerprint` naturally miss and re-extract on next refresh.

### 4. Test fixtures and layering

Copy the two supplied PDFs into `tests/fixtures/pdf-stroke-bold-join/` under ASCII slugs following existing fixture naming (`20250529-mystic-age-safety-rules.pdf`, `20250518-labor-epoch-comparison.pdf`). Keep filenames in Go test code generic and assert focused output substrings (not whole-file goldens).

- Pure-Go unit tests (no build tag): hyphen-continuation predicate table (`18-`/`во-`/`пристрасти-` true where appropriate; `материален? -`, `вопрос?-` false), `pushLineSeparator` space/hyphen behavior for dash endings, `suppressWordBoundarySpace`/`shouldInsertWordSpace` spacing cases, `LinesToHTML` paragraph separation on the reported pair of `StyledLine`s, and synthetic `TextChar{RenderMode: 2}` run splitting into `<strong>`.
- Native tests (`//go:build pdf_oxide_native && cgo`, e.g. in `migration_integration_native_test.go`): run `ProcessPDF(..., OutputPublication)` on both fixture PDFs and assert:
  - PDF 1: italic quote line (`<p><em>...материален?-</em></p>`) and `но, если будем` are separate `<p>` blocks; no `материален?-но` or `материален?но`; `<strong>1) что такое материя-то — мы уж точно познали` bold span present (allowing adjacent merged run text); Markdown contains no `?-_` broken delimiter and renders emphasis cleanly.
  - PDF 2: `<strong>` around `свой нынешний труд с собственным трудом 30` while `А как я могу сравнивать` outside `<strong>`; `30-летней давности?` preserved without `30летней`; `и правда отнимали` also bold.

## Risks / Trade-offs

- [Thick decorative fill-and-stroke outlines on non-bold font faces elsewhere get marked `<strong>` because stroke-width ratio is unavailable from the binding] → Limit rule to render modes 2 and 6 (never plain stroke-only mode 1 or invisible 3/7), verify on the existing 11+ fixture goldens/native suite so known publication fixtures do not gain unexpected bold, and revisit stroke-width support if real false positives appear.
- [Older `pdf_oxide` C struct layout mismatch if native library version differs from pinned 0.3.82] → Existing `Initialize()` enforces exact native version equality against `expectedNativeVersion` before opening documents; local development native library used for verification is 0.3.82.
- [Cache fingerprint bump triggers re-extraction of cached documents on refresh] → Expected behavior for pipeline fixes (`CacheFingerprint` exists for this); extraction is local CPU-only, no schema migration, and rollback to prior binary is safe because the older fingerprint simply misses and re-extracts.
- [Read You clients with already-synced RSS items keep showing old bodies until refreshed] → Server serves corrected HTML in subsequent RSS responses once rows re-extract; operators/users can refresh the feed in Read You (stable RSS GUIDs are unchanged by this change).

## Migration Plan

1. Merge and deploy the updated binary.
2. Existing stored publications are refreshed/reprocessed through normal refresh scheduling (or forced refresh) once their `CacheFingerprint` differs from `pdf-text-v61`; `SanitizedHTML` and RSS item content update in place with stable item GUIDs.
3. Rollback: redeploying the previous build restores `pdf-text-v60` fingerprints; non-matching cached rows simply recompute under the old logic with no schema changes.

## Open Questions

None.
