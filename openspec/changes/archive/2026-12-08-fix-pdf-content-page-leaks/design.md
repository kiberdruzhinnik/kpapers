# Design

## Context

See `proposal.md` for the observed leaks and expected outcomes. `extract_pdf` currently collects text lines and images per page, then removes recognized ads only from the first or last extracted page. A direct run on the supplied PDF shows the parser returning the final ad as extracted page 4, with its two images, between the article's third and fourth pages. The renderer also derives one `base_left` from all extracted lines and uses it to mark indented regions as blockquotes. Page-label cleanup compares each standalone number with `page_index + 1`; the misplaced ad page shifts the later article pages, so labels 4 through 8 fail that check. The PDF's opening article page itself is numbered `1`.

The current evidence proves that the extraction output has incorrect page ownership/order for some final-page content, but does not yet establish whether the cause is page-tree ordering, tagged content, or a `pdf_oxide` extraction behavior. The implementation should first make that association observable with a regression fixture and per-page diagnostics in tests, then choose the narrowest reliable correction.

## Goals / Non-Goals

**Goals:**

- Keep recognized boundary-ad text and images out of all published representations even when extraction does not place them at the end of the article flow.
- Remove the sample's standalone printed page numbers while preserving numbers that belong to article prose.
- Preserve real indented notice blockquotes without letting unrelated page margins classify ordinary article text as quoted.
- Preserve article text, the article's embedded chat image, and their reading order.
- Invalidate cached output after the extraction behavior changes.

**Non-Goals:**

- Add OCR for scanned PDFs.
- Remove unrelated inline images or arbitrary content merely because it appears after an article's final paragraph.
- Redesign general paragraph joining, heading detection, or publication-title handling.

## Decisions

### Establish reliable page ownership before filtering

Use the supplied PDF as a regression case and inspect the text and image results associated with each physical page. Correct the page association/order at the extraction boundary if the library returns final-page content under an earlier page. Apply boundary-ad recognition and removal while text and images still carry page identity, before article-wide formatting or Markdown generation.

This keeps promotion detection constrained to a dedicated boundary page and avoids deleting a matching phrase or unrelated illustration from genuine article content. If the library cannot reliably associate all objects with source pages, use a narrowly scoped promotion-block recognizer that can remove the complete ad text and its associated images from the observed misplaced block; do not discard neighboring article paragraphs or images.

**Alternative considered:** broaden the existing purchase-footer string check and keep stripping only the last extracted page. Rejected because the sample's Club text already meets the existing semantic pattern, yet the extracted result places it in the article body; a footer-prefix change alone cannot address misplaced images or text.

### Remove promotional pages before matching printed labels

Recognize and remove dedicated promotional pages wherever they occur in the extracted page list before matching standalone numeric labels against one-based content-page positions. Preserve labels wherever they occur in a page's line order and preserve isolated numbers that do not match the page position.

**Alternative considered:** infer an arbitrary numbering offset. Rejected because the sample's printed labels already match the article page positions; the extracted promotional page is what shifts the position check.

### Determine quote indentation from local body layout

Estimate ordinary body alignment from the relevant page or local article region after promotional content is excluded. Compare a candidate notice region with that baseline; do not use the minimum left coordinate across the entire PDF as the sole baseline. Keep the existing notice-heading and return-to-body behavior for genuine blockquotes.

**Alternative considered:** disable quote detection. Rejected because the existing `pdf-ingestion` contract requires visually indented notice regions to remain blockquotes.

### Bump the extraction pipeline revision

Increase the extraction pipeline revision when implementation changes are made so unchanged source PDFs are reprocessed and cached HTML, text, and Markdown are replaced with corrected output.

## Risks / Trade-offs

- [Page association remains library-dependent] -> Add assertions for the sample's per-page text and images before relying on boundary filtering; keep any fallback constrained to the recognizable ad block.
- [A real standalone number could look like a page label] -> Remove labels only when they form a consistent printed sequence and match page-position evidence.
- [A genuine quote could be missed by local baselines] -> Retain regression cases for the existing indented notice behavior and ordinary text after a quote.
- [A regression fixture may be large or carry redistribution constraints] -> Prefer the supplied PDF if repository fixture policy allows it; otherwise create a reduced fixture that preserves its page ordering, ad, numbering, and margin characteristics.

## Migration Plan

1. Add regression coverage for the supplied PDF or a reduced equivalent, including extracted Markdown/HTML, page-level content, image presence, printed labels, and quote markup.
2. Correct page association and promotion filtering, then fix sequence-based page-label cleanup and local quote baselines.
3. Bump the extraction pipeline revision so cached PDFs are reprocessed.
4. Deploy normally; rollback by reverting the code and revision change. A rollback build will re-extract content under its own revision on the next refresh.
