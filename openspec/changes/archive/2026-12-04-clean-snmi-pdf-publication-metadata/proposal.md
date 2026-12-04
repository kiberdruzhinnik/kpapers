# Proposal

## Why

СНМИ PDFs currently publish a standalone date and time such as `04.12.2026 12:12` as article content. Their provider suffix also appears in filename-derived titles, obscuring the useful date prefix.

## What Changes

- Identify СНМИ PDFs by the current filename form `YYYY-MM-DD [skladchik.org].pdf`.
- Remove a standalone `DD.MM.YYYY HH:MM` line when it appears as leading publication metadata in an identified СНМИ PDF.
- Remove the literal ` [skladchik.org]` suffix from displayed titles derived from filenames while retaining the `YYYY-MM-DD` prefix.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Add СНМИ-specific leading timestamp cleanup and filename-derived title normalization.

## Impact

- PDF first-page cleanup and filename-derived title handling in the Rust processing pipeline.
- RSS and Markdown export titles that are derived from PDF filenames.
- No change to stored/download filenames or article-body dates and times.
