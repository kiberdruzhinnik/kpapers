# Design

## Context

PDF finalization already removes recognized Skladchik boundary-ad pages, then trims selected Sponsr navigation from the end of the extracted page sequence. That navigation trim currently depends on finding a specific disclaimer sentence. Text pages and positioned images are held separately until final HTML is assembled.

## Goals / Non-Goals

**Goals:**
- Reuse the existing trailing-content cleanup point and recognize the standalone “Пропуск на новостной деск” marker.
- Apply the cutoff to page text and positioned images so generated text, HTML, and Markdown agree.
- Limit the new trigger to end matter near the PDF end; preserve article content if substantive prose continues after the marker.
- Cause cached PDFs to be reprocessed after the behavior changes.

**Non-Goals:**
- Remove Skladchik promotions that appear before the article ends, beyond existing boundary-ad handling.
- General-purpose detection of arbitrary advertisements, QR codes, or article endings.

## Decisions

1. **Extend trailing Sponsr cleanup rather than add a general content classifier.** Finalization already removes boundary ads before calling the trailing navigation cleanup. Extend that narrow stage to find the normalized standalone marker among the final three pages. Require at least two bracketed teaser titles after it and a trailing Russian date or time; the supplied PDFs have this card-and-date shape. A whole-document search could mistake in-article text for a cutoff.

   **Alternative considered:** Detect the marker anywhere in the PDF. Rejected because an article can mention the news desk and continue afterward.

2. **Treat only a marker followed entirely by navigation-card content as end matter.** Require at least two bracketed teaser titles and trailing date or time metadata. Compare other post-marker lines with the article's body-text size: ordinary body-sized prose invalidates the candidate even if a date follows it. Recognized Skladchik purchase copy remains allowed as promotional end matter. When accepted, truncate the marker page at the marker and discard every later page. This preserves content if the same text occurs before the actual article ending.

   **Alternative considered:** Always truncate at a marker in the final three pages. Rejected because an article could continue after a page break near the end.

3. **Keep image removal in reading order with the text cutoff.** Truncate positioned images after the marker on its page and remove images from every later page. Existing boundary-ad removal continues to handle standalone promotional pages before this stage.

   **Alternative considered:** Remove only images recognized as QR codes. Rejected because the user requested removal of everything after a trailing marker, and QR recognition is unnecessary for that behavior.

4. **Advance the extraction pipeline revision.** Change the PDF extraction revision from `pdf-text-v47` so existing cached outputs are regenerated through the normal cache invalidation path.

## Risks / Trade-offs

- [The marker is extracted with altered spacing or punctuation] → Normalize case and punctuation for matching while requiring the full standalone marker text.
- [An in-article marker is followed by text resembling teaser cards and dates] → Require the marker near the PDF end, multiple bracketed titles, and a trailing date or time; cover a marker followed by article prose in regression tests.
- [A trailing marker is present but post-marker content is not recognized as end matter] → Prefer preserving content over truncating without a confident end-matter match.

## Migration Plan

No database migration is required. Advancing the extraction revision makes existing cached outputs miss on the next normal refresh and be rebuilt. Reverting the revision restores the prior cache behavior.
