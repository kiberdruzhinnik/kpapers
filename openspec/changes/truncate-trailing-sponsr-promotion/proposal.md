# Proposal

## Why

Some Sponsr PDFs append navigation and promotional material after the article, including a “Пропуск на новостной деск” teaser block and Skladchik purchase promotions. This material appears in extracted text and can continue across later pages, even though it is not part of the article.

## What Changes

- Recognize the specific end-of-article “Пропуск на новостной деск” marker and stop extraction output at that point.
- Omit the marker and all subsequent page text and images, including later navigation teasers, promotional pages, and QR codes.
- Preserve the article body when the marker is absent or appears as ordinary article content rather than trailing end matter.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Specify removal of recognized trailing Sponsr navigation and promotion after article content.

## Impact

- `src/pdf_processing.rs`: trailing page and positioned-image cleanup during PDF finalization.
- PDF ingestion regression coverage for both supplied Sponsr PDFs and marker-absent content.
- Extraction pipeline revision and cached PDF reprocessing, if required by the implementation.
