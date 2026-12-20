# Design

## Context

See `proposal.md` for motivation and `specs/cloud-drive-pdf-export/spec.md` for the behavior contract.

`src/bin/kpapers-extract.rs` currently takes one provider folder URL and one output directory, validates the URL with `providers::validate_source_url`, lists direct child PDFs through provider modules, downloads them sequentially, and writes sanitized Markdown with `pdf_processing`. Existing ingestion code in `src/feed_api.rs` and `src/rss.rs` also calls `providers::validate_source_url` and the provider `list_root_pdfs` functions, so those contracts must remain folder-only.

The extractor already reuses shared modules through the crate library. The CLI is a separate binary, so adding input classification and output modes belongs in the binary with reusable provider resolution helpers in `src/providers/`.

## Goals / Non-Goals

**Goals:**
- Support folder links, supported provider PDF file links, and local `.pdf` paths in one CLI.
- Choose file versus directory output from the input source kind, not from how many PDFs resolve.
- Preserve existing folder behavior, extraction cleanup, naming safety, size limit, proxy behavior, and error/exit semantics.
- Keep provider file-link resolution behind provider APIs and existing download safety checks.

**Non-Goals:**
- Do not add feed/API ingestion support for provider file links or local files.
- Do not add local-directory scanning, globbing, or multiple source arguments in one invocation.
- Do not change PDF extraction, cleanup, OCR behavior, or web/RSS features.
- Do not add new third-party dependencies.

## Decisions

1. **Classify input before proxy validation.**
   - Use a small source classifier: URL-like inputs (scheme followed by `://`, plus existing `fixture:` support) go through provider validation; other strings are treated as local paths.
   - Validate `KPAPERS_PROXY_URL` only for network-backed sources, so a local PDF does not depend on proxy configuration. Existing folder URL behavior still validates proxy before provider requests.
   - Keep `E2E_FIXTURE_MODE` behavior available for fixture-based tests.
   - Alternative: keep validating proxy unconditionally. Rejected because local extraction has no network request and should not fail on an unrelated malformed proxy variable.

2. **Add extractor-specific provider source resolution without widening existing feed validation.**
   - Preserve `providers::validate_source_url` and `list_root_pdfs` for existing API/RSS callers.
   - Add provider resolution that returns both the source kind (folder vs single PDF) and the resolved PDF item(s):
     - Mail Cloud:
       - `/public/<owner>/<token>` remains a folder source.
       - `/public/<owner>/<token>/<filename>` is a single-PDF source. Decode and validate the filename segment, list the containing folder through the existing folder API, and match the exact file item by its provider path/`weblink`. Reuse the existing download dispatcher URL for the matched item.
     - Yandex Disk:
       - `/d/<token>` inspects the public root resource. A root file resource resolves as a single PDF source; a root directory keeps the existing paginated folder listing.
       - `/d/<token>?path=/...pdf` resolves that exact path through the provider resource API as a single PDF source.
     - Reject other queries, fragments, credentials, ports, hosts, and non-PDF or missing targets before downloading.
   - Network resolution and download both go through existing provider clients and `download_from_url`/redirect validation.
   - Alternative: fetch the viewer page or provider `weblink` directly in the CLI. Rejected because viewer URLs are not file downloads and direct fetching would bypass provider issuance and existing download safety.

3. **Represent resolved sources and output modes explicitly.**
   - Introduce a resolved-source result carrying:
     - source kind: folder or single PDF,
     - a list of resolved items whose download source is either a provider `RemotePdf` or a local file path.
   - Folder sources always produce a directory output mode; single-PDF sources always produce an exact file output mode. Do not derive output mode from the number of resolved files.
   - Alternative: choose output mode based on the count of found PDFs. Rejected because the same folder URL would change argument meaning if its PDF count changed from two to one.

4. **Share extraction and write orchestration, keep output naming policy source-specific.**
   - Extract the existing download -> `extract_pdf` -> cleanup sequence into a reusable helper returning Markdown text.
   - Folder mode reuses existing output-name sanitization, collision suffixing, directory creation, and per-file progress/summary reporting.
   - Single-file mode writes to the exact second argument path, creating missing parent directories first and overwriting an existing output file only after extraction succeeds. An existing directory or unwritable parent is reported as a filesystem error.
   - Local item loading validates regular file, `.pdf` extension, and `MAX_PDF_BYTES` before/after reading. Provider items keep existing provider size checks and safe download.
   - Alternative: duplicate the existing file loop for each input type. Rejected because extraction and cleanup behavior must stay identical across all source types.

5. **Keep container behavior binary-driven.**
   - The existing `Dockerfile.extractor` entrypoint accepts the same two positional arguments, so no runtime image change is required. Local PDF inputs in the container require the PDF and output destination paths to be bind-mounted.
   - Update `docs/pdf-extractor-cli.md` and the CLI usage text to document source kinds, output semantics, local input, and container examples.

## Risks / Trade-offs

- [Provider API response shape may differ for root file resources versus folder `_embedded.items`] -> Use explicit deserialization for both root resource and folder listing; cover root file, root directory, path-query file, missing path, non-PDF, and malformed responses with unit tests before wiring the CLI.
- [Mail Cloud file links may differ in percent-encoding or filename normalization from folder-listing `weblink` values] -> Decode URL path segments safely, reject separators and traversal segments after decoding, match against provider-listed file paths, and test names with spaces and brackets.
- [Yandex path-query links could be confused with folder share links] -> Treat presence of a valid single `path` query as a single-file link and reject other query parameters; preserve existing folder-link validation for app ingestion.
- [Local path could collide with URL-like text] -> Classify by URL scheme delimiter first; document that scheme-like strings are interpreted as URLs and plain filesystem paths as local inputs.
- [Output path edge cases for single-file mode] -> Create only missing parent directories, let filesystem errors propagate with contextual messages, and test relative filenames, nested paths, existing directories, and unwritable locations.
- [Error diagnostics could expose provider link tokens] -> Continue applying existing URL redaction to error messages and avoid printing full source URLs where not needed.

## Migration Plan

No persistent data or schema migration is needed. Existing folder-link invocations keep their behavior and remain compatible. Update CLI usage/tests and documentation together. Rollback is reverting the CLI/provider/docs changes; no stored state is created.

## Open Questions

None.
