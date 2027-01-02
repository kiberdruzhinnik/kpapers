# Design

## Context

Both PDFs from `https://cloud.mail.ru/public/2XTs/DffoivqV5` reproduce the reported attachments exactly through `pdf.ProcessPDF(originalFilename, content, maxBytes, OutputPublication)` (only export's trailing newline differs). Investigation with the pinned `pdf_oxide` 0.3.83 native library established three independent root causes:

1. **Inline page-1 purchase block.** Both PDFs start page 1 with four 14pt lines (`Y` ~792.8 down to 737.2, `X` ~36): `Этот курс приобретен честной совместной покупкой в Клубе «Складчик.org».` / `99% курсов...` / `Приглашаем зарегистрироваться... https://sklad.ch/8tG7BCV` / `чтобы получать обучающие курсы и электронные книги раньше всех.`, followed by a 12pt timestamp line `01 янв 08:30` or `02 янв 08:30`, then the 27pt article title (`site.go:114-178` only recognizes whole-page boundary ads; `isSkladchikPurchasePromotion` requires prefix `куплено на`, and `stripSponsrPreamble` at `site.go:199` requires a `sponsr` masthead in the first 6 lines). The closing blue Skladchik Club page is already removed by `removeSkladchikAdPages`.
2. **Blank separator page fallback render.** PDF 20270102 has 11 pages: article text ends on page 9, page 10 has 0 text lines (`lines=0`), and page 11 is the removed Club ad page. `pageHasOnlyPrintedPageLabel` (`images.go:429`) returns true for empty `lines` (asserted by `TestStandalonePageImageFallbackDetection`), so `bridge_native.go:233` calls `renderStandalonePageImage`. `renderedPageHasContentOutsidePrintedPageLabel` (`images.go:440`) scans for any pixel with `R<250 || G<250 || B<250` outside the text label mask. On rendered page 10 (1241x1754 px at 150 DPI) there are only 549 qualifying pixels, all on `y=1753` — the single bottommost pixel row (a faint page-edge rule). The fallback returns `PositionedImage{HTML: markup}` with `Y == nil` (`bridge_native.go:288`). Once page 11's ad text is removed and page 10 has no lines, that unpositioned image renders after the last article paragraph on page 9.
3. **Space-less provider suffix breaks Sponsr filename title repair.** The 20270102 filename is `20270102 Христиане...дона Хуана[skladchik.org].pdf` (no space before `[`). `filenameDisplayTitle` (`site.go:20`) only trims `" [skladchik.org]"`, and `sponsrTitleFromFilename` (`site.go:376`) also trims `" [skladchik.org]"` before slicing from the first `[`. It therefore returns `title = "[skladchik.org]"` with `ok = true`, and `repairSponsrTitleFromFilename` prepends `<h2>[skladchik.org]</h2>` above the ad lines. `NormalizeArticleHeadingHTML` (`render.go:12`) then moves that `<h2>` to the top and demotes the real `<h2>` title to `<h3>`.

Constraints and existing behavior to preserve:

- `openspec/specs/pdf-ingestion/spec.md` scenario `A boundary page contains ordinary article text` forbids removing a page merely for mentioning `skladchik.ORG`, and `Do not apply СНМИ timestamp cleanup to other filename forms` restricts SNMI `DD.MM.YYYY HH:MM` cleanup to `YYYY-MM-DD [skladchik.org].pdf` filenames. Our inline ad removal is content-pattern based, not SNMI timestamp based, so it does not conflict with the SNMI rule.
- `TestFilenameDisplayTitleKeepsDateAndRemovesProviderSuffix` requires `filenameDisplayTitle("2026-12-04 [skladchik.org].pdf") == "2026-12-04"` (date prefix preserved). Truncated suffix `" [sklad"` and first-`[` extraction in `sponsrTitleFromFilename` have existing regression tests (`site_regression_test.go:21`, `site_test.go:118`) and must keep working.
- `TestStandalonePageImageFallbackDetection` (`images_test.go:312`) requires `pageHasOnlyPrintedPageLabel(nil, ...)` to remain true and requires a single interior pixel at `(20,50)` on a `100x100` page to count as standalone content.
- `LinesAndImagesToHTML` (`render.go:370`) emits nothing for a page once it has no text lines and no images, and `FirstPage`/`FullText` are computed after line cleanup in `finalizePagesWithImages` (`extract.go:156-172`).

## Goals / Non-Goals

**Goals:**

- Strip the recognizable leading inline Skladchik purchase block and its immediately following standalone timestamp from page-1 lines before `FirstPage`, `FullText`, HTML, and Markdown are derived, so both `ExtractPDF` (CLI) and `ProcessPDF(..., OutputPublication)` benefit.
- Prevent page-edge hairline artifacts on textless pages from producing full-page white fallback images while keeping interior artwork preservation intact.
- Make `[skladchik.org]` suffix stripping space-insensitive and keep it out of Sponsr filename title repair.

**Non-Goals:**

- Changing `FilenameDisplayTitle` date-prefix retention or RSS item title date behavior (existing spec explicitly keeps the filename date).
- Changing global pixel-darkness thresholds, minimum dark-pixel counts, or `pageHasOnlyPrintedPageLabel` semantics for pages in the body of a document.
- Reworking `extractVectorFigures` bracketing on textless vector-art pages or quote-rule marking (`QuoteMember`) unrelated to the reported publication output.

## Decisions

### 1. Strip the inline purchase block at the `StyledLine` level on page 1

Add `stripLeadingSkladchikPurchasePreamble(page *[]StyledLine)` in `internal/pdf/site.go` and call it in `finalizePagesWithImages` (`internal/pdf/extract.go`) inside the `if len(pages) > 0` block immediately before `stripSponsrPreamble(&pages[0])`.

Matching algorithm (fail-closed):

1. Accumulate consecutive non-empty lines from the start of page 1, skipping blank lines, up to a cap of 6 non-empty lines. Track the accumulated `normalizedPromotionText` joined with spaces.
2. Stop extending once the accumulated text contains the closing phrase marker `"раньше всех"`. (Do **not** stop on `"sklad ch"` alone: the `https://sklad.ch/8tG7BCV` link sits on line 3 while ad sentence continuation `чтобы получать ... раньше всех.` is line 4.)
3. Accept the accumulated span only if its first non-empty normalized line starts with `"этот курс приобретен"` and the whole span contains all of `"честной совместной покупкой"`, a domain marker (`"skladchik org"` or Cyrillic `"складчик org"`, since the inline block writes `«Складчик.org»` in Cyrillic), `"sklad ch"`, and `"раньше всех"`. If the cap is hit without all markers, strip nothing.
4. After the accepted span, look ahead over blank lines to at most one next non-empty line and consume it as the publication timestamp only when `len(strings.Fields(t)) == 3`, `runeCount(t) <= 20`, and `hasPublicationTimestamp(t)` (existing helper at `site.go:75` already recognizes `01 янв 08:30` and `02 янв 08:30`). A loose `hasPublicationTimestamp` match alone is not enough because it returns true for sentences containing a month abbreviation and any `HH:MM` substring.
5. Remove the matched prefix only if at least one non-empty line remains afterward (never empty page 1). Slice `(*page)[firstKeptIndex:]` so original line geometry (`Y`, `Size`, `Left`) is preserved for downstream heading detection. Page count and `pageImages` slice alignment are unchanged; existing `stripImagesAboveFirstContentLine` (`site.go:648`, called at `extract.go:162`) continues to drop page-1 images above the first remaining content line.

Alternatives considered:

- *Extending `isSkladchikBoundaryAd` / `removeSkladchikAdPages`*: wrong, because this ad shares page 1 with the title and body; removing the page would delete the article opening.
- *Stripping HTML/Markdown paragraphs post-render in `ProcessPDF`*: would leave `FullText`, `FirstPage` (used by `classifyPromotion`), and CLI `ExtractPDF` Markdown dirty, and risks re-running heading normalization inconsistently.

### 2. Ignore the outer page margin when checking for standalone fallback artwork

Modify `renderedPageHasContentOutsidePrintedPageLabel` in `internal/pdf/images.go` so its rendered-pixel scan skips pixels within a thin outer margin of the rendered page bounds:

- Compute a ~2 PDF-point inset converted to rendered pixels per axis: `marginX = max(1, ceil(2 * float64(bounds.Dx()) / float64(media.Width)))` and similarly `marginY` using `media.Height`, with a guard falling back to 1px if `media.Width`/`media.Height` are non-finite or `<= 0` (protects fuzz and synthetic test inputs).
- Before the existing `<250` darkness check, skip any pixel `(x, y)` whose offset from `bounds.Min.X`/`bounds.Min.Y` or distance to `bounds.Max.X-1`/`bounds.Max.Y-1` is `< marginX` / `< marginY`. Keep the label-mask logic and darkness threshold unchanged.

On page 10 of PDF 20270102, `marginY` at 150 DPI is `ceil(2*1754/841.9) = 5` px; all 549 qualifying pixels are at offset `1753` (1px from the bottom edge, `< 5`), so detection returns false, `renderStandalonePageImage` returns nil, and page 10 produces neither text nor images. In the existing unit test on a `100x100` image, `margin` is 2px and `(20,50)` stays well outside the margin, so it still passes.

Alternatives considered:

- *Minimum non-white pixel count or connected-component size*: breaks the documented/tested single-pixel standalone-content expectation and is fragile for thin line drawings.
- *Dropping all textless pages adjacent to removed ad pages*: could silently discard a genuine textless vector-art page sitting before an ad page.
- *Raising the `250` brightness cutoff to ~245*: brittle across render DPIs and antialiasing; a slightly darker border rule would still pass.

### 3. Space-insensitive provider suffix trimming and a provider-tag guard

In `internal/pdf/site.go`:

- Add `trimSkladchikProviderSuffix(stem string) string`: if `stem` ends case-insensitively with `[skladchik.org]`, slice off that tag and `strings.TrimRight` trailing `' '` and `'\t'`. Return unchanged otherwise.
- In `filenameDisplayTitle`: `stem = trimSkladchikProviderSuffix(stem)` in place of `strings.TrimSuffix(stem, " [skladchik.org]")`. Preserves `2026-12-04` for the spaced form and removes the glued-on tag for the unspaced form.
- In `sponsrTitleFromFilename`: apply `trimSkladchikProviderSuffix(stem)` before the existing `" [sklad"` trim and first-`[` extraction. For `20270102 Христиане...[skladchik.org].pdf`, the stem after trimming has no `[`, so the function returns `("", false)` via its existing `strings.HasPrefix(title, "[")` check and `repairSponsrTitleFromFilename` leaves the extracted HTML untouched. Add a defensive guard rejecting a candidate title whose trimmed lowercase form equals `"[skladchik.org]"` (covers filenames like `[skladchik.org] ...` where the tag is at the front).

After inline ad removal and the filename fix, `ProcessPDF(..., OutputPublication)` finds the real in-PDF `<h2>` via `firstHeading` in `NormalizeArticleHeadingHTML` and emits it at the top with the lead paragraph following directly.

### 4. Cache revision bump and regression coverage

- Increment `extractionPipelineRevision` in `internal/pdf/extract.go` from `62` to `63` (`CacheFingerprint` already formats `"pdf-text-v" + strconv.Itoa(extractionPipelineRevision) + ":pdf_oxide:" + sourceFingerprint`). Update hardcoded `pdf-text-v62` expectations in `internal/pdf/extract_test.go`, `internal/pdf/extract_native_test.go`, `internal/services/pdf_processor_test.go`, and `tests/e2e/migration_rollback.py`, plus the `pdf-text-v62` labels in `internal/pdf/golden_report_native_test.go` and `tests/fixtures/golden/README.md`, and revision text in `docs/pdf-behavior.md`, `docs/refresh-and-cache.md`, and the stale `cache revision 60` string in `docs/testing.md`.
- Commit the two public PDFs from the link under `internal/pdf/testdata/skladchik-chrome/` with simple ASCII filenames (~405 KB and ~443 KB). Use package-local `testdata` rather than `tests/fixtures/` because `TestNativePDFGoldenDiffReport` requires every PDF under `tests/fixtures` to belong to the cross-language baseline manifest (`testdata/baseline/pdf/extraction`).
- Add pure-Go unit tests (no build tag) for line stripping, negative mentions, timestamp non-consumption on prose, `filenameDisplayTitle` / `sponsrTitleFromFilename` variants, and `renderedPageHasContentOutsidePrintedPageLabel` with bottom-edge hairline vs interior pixel. Add a `//go:build pdf_oxide_native && cgo` integration test calling `ProcessPDF` with the exact original Russian filenames and `OutputPublication`, asserting ad/timestamp absence, exact `<h2>` title (and no `[skladchik.org]` heading or `<h3>` title), zero `<img` in the 20270102 output, and preserved opening/ending body sentences.

## Risks / Trade-offs

- [Inline block phrasing changes slightly on future exports and fails closed, leaving the ad visible] → Keep markers specific to stable shared phrases (`этот курс приобретен`, `честной совместной покупкой`, `skladchik org`, `sklad ch`, `раньше всех`) with a 6-line cap; future phrasing variants can extend the prefix list without loosening the negative cases.
- [A genuine line-art drawing drawn right on the outer 2pt edge of a textless page is ignored] → 2pt is narrower than normal artwork margins; standalone interior artwork remains preserved and embedded raster/vector-crop paths are untouched.
- [Titles with a leading `[` category on filenames that also carry a space-less provider suffix rely on first-`[` slicing] → Existing behavior slices from the first `[` of the stem (e.g. `[Философское] ...[skladchik.org].pdf` still yields `[Философское] ...` after suffix trimming), so genuine Sponsr category titles continue to work.

## Migration Plan

1. Deploy the updated binary with `extractionPipelineRevision = 63`.
2. On the next scheduled or forced refresh, `CacheFingerprint` changes from `pdf-text-v62:...` to `pdf-text-v63:...`, so cached entries miss and re-extract automatically. Successful results update stored text/HTML/Markdown in place; on extraction failure existing last-success retention keeps the previous content available.
3. No database migration, API change, or stored-filename change is required. Rollback is redeploying the previous binary, whose `pdf-text-v62` fingerprint simply misses or reuses prior v62 cache rows.
