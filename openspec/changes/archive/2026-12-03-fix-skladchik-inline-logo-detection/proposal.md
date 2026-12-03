# Proposal

## Why

The supplied PDF still publishes a Skladchik banner between paragraphs even though inline logo removal is already specified. The current detector's image-shape and color assumptions do not reliably recognize this PDF's logo variant, leaving promotional content in the article.

## What Changes

- Extend inline Skladchik logo recognition to cover the supplied PDF's banner representation.
- Preserve unrelated embedded images and the article text around an omitted banner.
- Ensure changed recognition behavior is applied to cached PDFs through the extraction pipeline revision.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: refine the requirement and scenarios for omitting recognizable inline Skladchik promotional logos, including the supplied variant and retention of unrelated images.

## Impact

- `src/pdf_processing.rs`: inline PDF image decoding, Skladchik banner recognition, and extraction pipeline revision.
- `src/pdf_processing.rs` tests: representative banner variants and non-banner image retention.
- Processed PDF cache entries will be regenerated when the extraction pipeline revision changes.
