# Design

## Context

See `proposal.md` for the motivation and `specs/pdf-ingestion/spec.md` for the behavior contract. The native PDF bridge already extracts embedded images and crops vector figures, and the pipeline has per-image and per-document rendering budgets. Its cache key includes a pipeline revision. Publication classification operates on the filename and normalized first-page text.

## Goals / Non-Goals

**Goals:**

- Retain visible page content when a page has no prose and image extraction produced no image.
- Keep full-page rendering bounded and avoid turning page-number-only pages into images.
- Keep explicit advertisement detection while removing the generic body-word false positive.
- Make the cache key revision follow the extraction revision constant.

**Non-Goals:**

- Add OCR or change the native text extraction engine.
- Replace embedded-image and local vector-crop extraction on pages where those paths already produce images.
- Change provider download behavior, publication APIs, or the existing promotion signals beyond the bare-word false positive described in the spec.

## Decisions

### Use a full-page render only as a last-resort image fallback

When a page's extracted lines are empty or contain only its matching printed page label, retain the existing embedded-image and vector-crop paths first. If they return no image, render the whole page at the existing 150 DPI setting, encode it with the existing JPEG optimizer, and place it in that page's output. Apply the existing render, image-count, pixel, and inline-byte limits before embedding it.

This keeps the normal positioned-image output unchanged and avoids emitting a second image on pages where extraction already succeeded. Rendering every page would duplicate content and increase CPU and output size. Increasing only the vector crop threshold would still leave pages whose paths cannot be interpreted without a useful image.

### Detect content outside the page-label area

Determine whether the fallback render contains visible pixels outside the matching printed page label's padded bounds. This avoids treating the label itself as page artwork while allowing small graphics to qualify. A fixed whole-page pixel-percentage threshold was rejected because it can miss small vector artwork.

### Require an explicit leading advertisement marker for the generic word

Retain the existing recognized promotion phrases and detect the bare `Реклама` label only at the beginning of first-page content, after allowed opening punctuation. Do not treat a later prose occurrence of the bare word as a promotion signal. This narrows the generic keyword without weakening the named promotional phrases already covered by tests.

### Derive cache identity from the pipeline revision

Build the cache fingerprint's revision segment from `extractionPipelineRevision` instead of maintaining a second hard-coded version string. Increment the revision for this behavior change so the normal refresh path reprocesses cached PDFs. No database schema migration is required.

## Risks / Trade-offs

- **A full-page fallback rasterizes vector artwork and includes the printed page number visually** → Keep it limited to pages with no extracted image and no prose, and use the existing bounded 150 DPI conversion. The page number remains omitted from extracted text.
- **Non-content rendering marks outside the page-label area could trigger a fallback image** → Limit fallback to pages with no prose and no extracted image, and keep the existing image budgets in force.
- **Revision 62 causes cached documents to be processed again** → Reprocessing is lazy on the next refresh; failed processing continues to preserve the last successful cached version.

## Migration Plan

Deploy the new pipeline revision and allow scheduled or manual refresh to rebuild affected cached extractions. To roll back, deploy the previous code and revision; cache identity mismatch will cause the older pipeline to regenerate content on refresh. No data migration is needed.
