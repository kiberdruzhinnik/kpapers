# Proposal

## Why

Some PDFs contain a short title preview that repeats the beginning of the full article headline. The preview is currently emitted as the document heading while the full headline remains in the body, splitting the title and leaving publication metadata between the two in some files.

## What Changes

- Prefer a clear expanded article headline over a duplicate short filename/preview heading.
- Omit the duplicate preview and intervening publication date/time or reading-duration metadata so the complete headline begins the published article.
- Preserve the existing heading hierarchy, disclaimer, and article body when recovering the full title.
- Cover the supplied Russian List, Coffee with a Banker, Crimean Bridge, and New Impeachment PDFs with regression examples.

## Capabilities

### New Capabilities

### Modified Capabilities
- `pdf-ingestion`: Define how expanded article headlines replace duplicate filename previews and how intervening publication metadata is removed.

## Impact

Affected behavior is in PDF title recovery and extracted-text/HTML rebasing. Regression coverage uses the four supplied PDFs and the existing PDF extraction example workflow. No public API or dependency changes are expected.
