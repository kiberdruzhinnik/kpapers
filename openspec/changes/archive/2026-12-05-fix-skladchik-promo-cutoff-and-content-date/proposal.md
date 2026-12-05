# Proposal

## Why

Two cleanup regressions remain visible in published Skladchik PDFs: a filename-derived date can be injected into article content as a fallback heading, and images such as QR codes can survive a trailing promotion cutoff. This leaves the article body cluttered even though the filename and RSS title should keep the date and the promotional tail should be omitted.

## What Changes

- Keep the date in the stored filename and RSS item title, while preventing it from being added as a fallback heading in extracted article content for date-named Skladchik PDFs.
- When a recognized trailing “Пропуск на новостной деск” block is removed, also omit images below its marker on that page and all images on subsequent pages.
- Reprocess cached extraction output after changing the content cleanup behavior.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Keep filename-derived dates out of article content while preserving RSS titles, and keep images consistent with trailing promotion cutoffs.

## Impact

- `src/pdf_processing.rs`: filename fallback heading normalization and positioned-image truncation.
- PDF ingestion spec and regression coverage for dated Skladchik titles and same-page images after the cutoff.
- Extraction pipeline revision and cached PDF reprocessing.
