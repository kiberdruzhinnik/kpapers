# Proposal

## Why

Some Sponsr PDFs place a date-only publication value and reading duration immediately after the article title. These values currently appear as article content below the title, making the extracted opening differ from the intended article heading and body.

## What Changes

- Preserve the filename-derived article title as the first `<h2>`.
- Omit recognizable date-only and reading-duration metadata immediately following that title.
- Preserve the first article paragraph and subsequent content.

## Capabilities

### New Capabilities

### Modified Capabilities
- `pdf-ingestion`: Extend Sponsr publication metadata cleanup to cover metadata immediately following the article title.

## Impact

Affected behavior is in Sponsr PDF preamble cleanup and the processed HTML/text outputs. Regression coverage will use the supplied “Корпоративная скотина” PDF. No public API or dependency changes are expected.
