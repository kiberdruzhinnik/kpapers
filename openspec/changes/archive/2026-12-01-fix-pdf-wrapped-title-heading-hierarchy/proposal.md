# Proposal

## Why

Some PDFs split one long article headline across visually continuous lines, but extraction can promote only the first line to the title. In addition, the current heading hierarchy uses `<h1>` for titles, while the desired published markup starts at `<h2>` and reserves bold text for headings deeper than `<h3>`.

## What Changes

- Join a wrapped article headline into one title heading when the lines form one visual title, including the supplied `[Новостной деск]` example.
- Start the document heading hierarchy at `<h2>`, use `<h3>` for the next level, and render deeper heading levels as bold text using `<b>` rather than heading tags.
- Ensure generated article HTML contains no `<h1>` or `<h4>` and deeper heading tags.
- Increment the PDF extraction pipeline revision so cached PDFs are reprocessed with the new markup.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Define wrapped-title recognition and the revised heading hierarchy for extracted and published PDF content.

## Impact

- PDF text and HTML formatting in `src/pdf_processing.rs`.
- RSS and Markdown export normalization and supported markup.
- HTML validation and PDF extraction regression coverage.
- The extraction pipeline revision used in cache fingerprints; existing PDFs will be processed again.
