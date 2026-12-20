# Proposal

## Why

`kpapers-extract` currently only accepts public cloud folder URLs and always writes one Markdown file per PDF into a directory. Users who have a single shared PDF link or a local PDF file cannot extract it without first building or uploading a folder, and direct single-file workflows are needlessly tied to folder output semantics.

## What Changes

- Accept a specific PDF file link from Mail Cloud or Yandex Disk in addition to supported public folder links, resolving it through the provider API with the existing download-safety policy.
- Accept a local PDF file path as the input source.
- Make the second CLI argument's meaning depend on the input source kind:
  - Folder link: output directory (created if absent), writing one Markdown file per successfully extracted PDF, including when the folder contains only one PDF.
  - Direct provider file link or local PDF: exact Markdown output file path (parent directories created).
- Keep existing PDF extraction, cleanup, filename sanitization, size limits, proxy behavior for network sources, per-file failure reporting, and exit status behavior.
- Update CLI usage, documentation, and container usage examples for the new inputs and output shapes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-drive-pdf-export`: Accept provider file links and local PDF files as sources, and select single-file or directory output based on the input source kind rather than PDF count.

## Impact

- `src/bin/kpapers-extract.rs` argument parsing, source dispatch, output path creation, and tests.
- Provider modules under `src/providers/` for direct file-link validation, resolution, and Yandex Disk root resource inspection.
- Existing `pdf_processing` API usage remains the extraction and cleanup entry point.
- `docs/pdf-extractor-cli.md` and the extractor CLI/container usage contract.
- No database, web API, RSS feed, or PDF extraction algorithm changes.
