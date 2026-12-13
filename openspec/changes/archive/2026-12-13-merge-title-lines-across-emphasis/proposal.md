# Proposal

## Why

Wrapped document titles can be split into separate blocks when a line changes emphasis, even when size and layout show that it continues the same title. For example, the supplied PDF's title ends with a bold “Трамп” on its own line and should be one header.

## What Changes

- Merge visually continuous title lines into one document header when typography and layout support a continuation, even if emphasis differs between lines.
- Preserve inline emphasis within the combined title and keep the following lead as a separate paragraph.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Clarify that supported wrapped title lines remain one header across emphasis changes.

## Impact

- PDF title-line grouping and heading rendering in `src/pdf_processing.rs`.
- Regression coverage for a mixed-emphasis wrapped title and the `pdf-ingestion` specification.
