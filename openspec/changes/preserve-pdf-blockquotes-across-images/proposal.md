# Proposal

## Why

PDF passages marked as quotations by an orange vertical rule can be split into ordinary prose and a blockquote when extraction crosses a page boundary or an embedded image. The published text should retain one continuous quote around all of its text segments while preserving images in their original reading position.

## What Changes

- Preserve quote membership for a visually continuous orange-rule passage across page boundaries and intervening embedded images.
- Keep images at their original reading positions within the quoted passage without allowing them to terminate the blockquote.
- Add regression coverage for text before and after an image and for continuation onto the next page.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Preserve visually continuous PDF blockquotes across page and image boundaries.

## Impact

- PDF layout reconstruction and HTML/Markdown rendering in `src/pdf_processing.rs`.
- PDF ingestion behavior specification and focused regression tests.
