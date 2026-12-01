# Design

## Context

See `proposal.md` for the supplied PDF cases. PDF extraction currently has separate continuation decisions for adjacent pages (`page_boundary_continues`) and large within-page gaps (`large_gap_continues_sentence`). The latter recognizes an unfinished phrase followed by an opening quote; the former classifies the first character as lowercase or uppercase (with a special case for an opening parenthesis). Both paths also apply font-size, style, and horizontal-position checks. Existing quote regressions exercise only the within-page path, and the synthetic uppercase parenthetical regression uses uniform line properties.

## Goals / Non-Goals

**Goals:**

- Apply consistent, conservative continuation evidence at page boundaries and within pages.
- Preserve the existing style and layout safeguards and genuine paragraph boundaries.
- Reproduce the supplied PDF cases in tests without requiring CI to download the full document.
- Invalidate cached extraction when the corrected behavior changes output.

**Non-Goals:**

- Join every line beginning with a quote or uppercase letter.
- Change PDF text extraction engines or introduce OCR.
- Rework unrelated paragraph, heading, or quote formatting behavior.

## Decisions

- Share or centralize the textual continuation classification used by page-boundary and large-gap handling. An opening quote followed by lowercase quoted prose can indicate continuation when the preceding text is unfinished; quote punctuation alone is insufficient. Keep the geometry and style checks appropriate to each layout context. This avoids the current gap where quote evidence is implemented only for within-page gaps. Duplicating the quote rule in both functions is a smaller local edit but risks the two paths diverging again.
- Diagnose the parenthetical example using the parser's actual extracted line text, font sizes, styles, and horizontal positions before adjusting compatibility thresholds. Represent the relevant actual line properties in a focused fixture so tests catch the regression without checking in or fetching the entire source PDF. Relaxing the safeguards without identifying the failing condition could join unrelated paragraphs.
- Add page-boundary regressions for both quoted passages and the uppercase open-parenthetical passage, plus a negative case where completed prose is followed by a new quoted paragraph. Assert extracted text and HTML paragraph structure.
- Bump `EXTRACTION_PIPELINE_REVISION` when the behavior change lands so cached text and HTML are regenerated.

## Risks / Trade-offs

- [Risk] A new paragraph can begin with a quote after unfinished-looking text. → Require compatible layout and styling, quote content that begins as a continuation, and a preceding line that is syntactically unfinished; retain negative tests for completed paragraphs.
- [Risk] A fixture may not preserve the relevant PDF layout difference. → Capture the real parser's line properties from the supplied document and encode those values in the focused fixture before changing the compatibility logic.
- [Trade-off] The shared classifier must support different evidence at page edges and within a page. → Keep textual evidence common while leaving layout compatibility thresholds explicit for each context.

## Migration Plan

No database migration is needed. Increase the PDF extraction pipeline revision so cached extraction is recomputed on the next refresh. If the behavior change causes a regression, revert the classifier change and its tests; the previous revision will then be used by the reverted code.
