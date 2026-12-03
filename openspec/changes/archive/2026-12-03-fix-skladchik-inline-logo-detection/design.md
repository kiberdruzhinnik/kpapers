# Design

## Context

See proposal.md for the motivation and specs/pdf-ingestion/spec.md for the behavior contract. `optimize_pdf_image` calls `is_skladchik_banner` before embedding decoded PDF images. The current classifier requires a wide image, orange wordmark pixels, multicolor pixels in the left mark, and a substantial dark background. The supplied PDF's inline logo is a 645 by 57 image with a soft mask; its logo cues should be recognized without making a dark background mandatory.

## Goals / Non-Goals

**Goals:**

- Recognize the supplied banner from the decoded image data and omit it before publication.
- Preserve unrelated images, including wide images that lack the Skladchik wordmark and multicolor mark combination.
- Ensure cached extraction is regenerated when recognition behavior changes.

**Non-Goals:**

- Remove all promotional or decorative images from PDFs.
- Change the separate full-page Skladchik advertisement handling.
- Change how inline images are positioned, compressed, or serialized.

## Decisions

### Treat dark background as an optional banner variant

Keep the existing geometry and color-distribution checks, but do not require a large dark-background area when the wide image contains both the orange Skladchik wordmark and the distinctive multicolor mark. This recognizes the supplied variant while requiring a combination of cues that unrelated charts and photographs are unlikely to share.

An alternative is to render each full PDF page and classify a crop of the rendered page, which would incorporate PDF transparency and compositing. That adds page-rendering work to image extraction and is unnecessary if the embedded image's color data already preserves the logo cues.

### Add regression coverage from the supplied image representation

Add representative pixel-level coverage matching the supplied banner's light or masked background, and retain negative coverage for unrelated images. Include an extraction-level assertion that the banner is omitted while text surrounding its position remains in reading order. Keep the synthetic dark-background banner case to preserve recognition of the existing variant.

An alternative is a fixture containing the entire supplied PDF. A focused banner fixture exercises the relevant image classifier with less unrelated document data and avoids coupling the test to the rest of the article.

### Bump the extraction pipeline revision

Increment `EXTRACTION_PIPELINE_REVISION` with the behavior change so unchanged PDFs are reprocessed and cached HTML no longer retains the banner.

## Risks / Trade-offs

- [Relaxing the background cue could classify a different wide, colorful image as promotional] -> Keep the aspect-ratio gate and require both the orange wordmark signal and multiple distinct mark colors; test non-banner wide images.
- [A fixture may not reproduce how the PDF decoder applies the soft mask] -> Derive the regression pixels from the decoded image representation used by `PdfImage::to_dynamic_image`, and retain a document-level check for the supplied PDF if it can be included without making the fixture unnecessarily large.
- [Existing cached entries continue showing the logo if the extraction revision is unchanged] -> Make the revision bump part of the implementation task and verify the cache key uses it.

## Migration Plan

No schema or user data migration is needed. Deploy the detector change with an extraction pipeline revision bump; normal refresh processing will regenerate cached extraction for unchanged source files. Rolling back restores the previous detector and revision, though entries reprocessed by the newer version remain readable cached content.
