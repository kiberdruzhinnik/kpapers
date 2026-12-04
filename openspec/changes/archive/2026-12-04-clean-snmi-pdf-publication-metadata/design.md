# Design

## Context

PDF extraction currently produces content without receiving the filename. The CLI and manual extraction API both call `repair_sponsr_title_from_filename` after extraction, so this filename-aware stage is a shared point for publication cleanup. RSS item titles and filename-fallback HTML/Markdown titles are also derived separately from the filename. See proposal.md for motivation and specs/pdf-ingestion/spec.md for the behavior contract.

## Goals / Non-Goals

**Goals:**
- Reuse the existing filename-aware processing path for the СНМИ-specific timestamp rule.
- Keep the transformation consistent across extracted text, HTML, Markdown, and first-page preview.
- Normalize displayed filename titles without changing stored or download filenames.

**Non-Goals:**
- OCR or visual masthead recognition.
- Removing date/time text from article titles or body paragraphs.
- Renaming downloaded PDFs or changing provider listing behavior.

## Decisions

1. **Use the exact current filename shape as the СНМИ classifier.** Match a basename consisting of a valid ISO date, one space, `[skladchik.org]`, and the `.pdf` extension. This is the current convention the user identified as exclusive to СНМИ PDFs. Do not infer СНМИ from incidental body mentions or the provider suffix alone.

   **Alternative considered:** Recognize the visible first-page masthead. The current `pdf_oxide` extraction is text-only, and the masthead is not present in this PDF's extracted text. OCR or image recognition would add complexity without improving on the existing exclusive filename signal.

2. **Remove only the first standalone timestamp line for classified PDFs.** Accept `DD.MM.YYYY HH:MM` as one line at the beginning of publication content, before the article title. Update all derived text views together. Do not search or replace timestamps later in the document.

   **Alternative considered:** Globally remove matching date/time strings. Rejected because publication and historical dates in article content are meaningful.

3. **Normalize filename-derived display titles in shared title formatting.** Strip the literal ` [skladchik.org]` suffix after removing the PDF extension, preserving the date prefix. Apply this to RSS titles and filename-based fallback headings/titles. Keep the underlying filename intact for storage, provider identity, and downloads; content-derived article headings remain authoritative.

4. **Advance the PDF processing revision.** Existing cached extracted text and HTML can otherwise continue to include the timestamp. The revision change will make unchanged source PDFs eligible for reprocessing under the existing cache invalidation behavior. Display-title normalization is computed at publication time and does not require rewriting stored filenames.

## Risks / Trade-offs

- [The exclusive filename convention changes or is reused for another publication] → Keep the classifier exact and update its rule alongside any naming convention change; verify nonmatching filename forms preserve timestamps.
- [Older content remains cached] → Advance the processing revision so normal refreshes reprocess unchanged PDFs.
- [Suffix formatting varies] → Strip only the exact literal suffix and leave other filename text untouched.
