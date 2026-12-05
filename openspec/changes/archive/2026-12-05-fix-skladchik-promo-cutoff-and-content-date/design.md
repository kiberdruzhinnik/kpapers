# Design

## Context

See proposal.md for the observed failures and desired behavior. Filename-derived RSS titles and article-content headings are produced separately, but the shared HTML normalizer currently inserts a filename-derived heading when no title heading was extracted. Trailing news-desk cleanup uses a narrow signature to avoid truncating article prose; the supplied Sponsr PDFs show that the signature does not consistently remove their trailing navigation and QR promotion. The existing positioned-image cutoff uses PDF page coordinates, where larger y values appear earlier in reading order, and has regression coverage for images on either side of a marker.

## Goals / Non-Goals

**Goals:**

- Keep the date in the stored filename and RSS item title while leaving it out of synthesized article content.
- Make trailing navigation recognition handle both supplied PDF layouts and keep text and images aligned to the accepted cutoff.
- Preserve the safeguard that avoids truncating article prose after an in-article marker.
- Reprocess cached HTML generated with the old fallback-heading behavior.

**Non-Goals:**

- Remove valid dates from article titles or body paragraphs.
- Change filename generation or RSS item title formatting.
- Reverse the existing PDF-coordinate image ordering, or remove unrelated article images.

## Decisions

1. **Keep RSS title generation separate from article-content fallback.** The RSS item title remains derived from `filename_display_title`. For the exact dated Skladchik filename form, article HTML normalization will not insert that date as a synthetic heading when extraction has no title heading. Preserve the extracted content and its heading hierarchy without a filename-derived content title. Other filename formats retain their current fallback behavior.

   When the leading publication timestamp heading has been removed and the extracted article title is the first remaining `h3`, promote it to the article's `h2` title and shift following section headings down one level. This keeps the article title at the same top-level heading as other published documents.

   **Alternative considered:** Remove the date from the filename-derived title globally. Rejected because the date is required in the RSS title and the user asked to retain it there.

2. **Tune the narrow trailing-navigation recognizer against the supplied PDFs.** Use the attached “Старые деньги” and CrimsonAlter documents as regression inputs. Identify which part of the current trailing marker, teaser, date, or end-matter signature rejects each layout, then adjust recognition only as needed to accept those trailing blocks. Keep the existing article-prose continuation guard. Once accepted, truncate text and images at the marker in the same reading order used by HTML rendering; retain images before the marker and omit images after it and on later pages.

   **Alternative considered:** Truncate at any occurrence of the marker. Rejected because the marker can occur before the article ends and the system must preserve subsequent article prose.

3. **Advance the extraction pipeline revision.** The article-content HTML is cached after filename-aware normalization. A revision change will make existing entries eligible for reprocessing so old synthetic date headings and untrimmed promotions do not persist in cache.

## Risks / Trade-offs

- [A trailing navigation layout is accepted when article prose follows it] → Keep and extend regression coverage for markers followed by substantive prose; retain the current continuation guard.
- [A date-named PDF has no extracted title and loses a useful heading] → Preserve the date in the separate RSS title and begin article content with its extracted text.
- [Older cached entries continue to show prior output] → Advance the extraction pipeline revision and verify cache invalidation behavior.

## Migration Plan

No database migration is required. Advance the PDF extraction pipeline revision so the next normal refresh regenerates cached content. Reverting the revision restores the previous cache identity and normalization behavior.
