# Tasks

## 1. Keep filename dates out of article content

- [x] 1.1 Update filename-aware article HTML normalization so dated Skladchik filenames remain RSS titles but are not inserted as fallback article headings; verify HTML and Markdown begin with extracted content while RSS title remains `2026-11-05`.
- [x] 1.2 Add regression coverage for both date-named Skladchik PDFs and for PDFs with a recognized extracted article title; verify the date is absent from fallback article content and article titles are not replaced.
- [x] 1.3 Promote the first extracted `h3` article title to `h2` after removing a leading timestamp heading in a date-named Skladchik PDF; verify subsequent section levels and Markdown output.
- [x] 1.4 Verify that standalone bold section labels in date-named Skladchik PDFs are emitted as Markdown `###` beneath the `##` article title.

## 2. Remove supplied trailing navigation and QR promotions

- [x] 2.1 Add regression fixtures for the supplied “Старые деньги” and CrimsonAlter PDF layouts; verify current cutoff recognition and record whether text, teasers, purchase copy, and QR images remain in extracted text, HTML, or Markdown.
- [x] 2.2 Adjust trailing navigation recognition to accept both supplied end-matter layouts while preserving the article-continuation guard; verify marker, teasers, QR promotion, and later-page content are removed while article text and images before the marker remain.
- [x] 2.3 Retain or extend positioned-image cutoff regressions for the PDF reading-order coordinate convention; verify images before the marker remain and images after it or on later pages are omitted.

## 3. Refresh cached output

- [x] 3.1 Advance the PDF extraction pipeline revision and update cache fingerprint expectations; verify unchanged source PDFs are reprocessed and their refreshed article HTML no longer contains the fallback date heading or trailing promotion.
