# Tasks

## 1. Provider file-link resolution

- [x] 1.1 Add Mail Cloud extractor source parsing for folder links and `/public/<owner>/<token>/<filename>` file links: decode and validate the filename segment, resolve the exact PDF through the folder listing and download dispatcher, reject missing/non-PDF/traversal/malformed targets, and verify with unit tests for encoded names, missing files, non-PDF files, and unsupported URLs.
- [x] 1.2 Extend Yandex Disk resource parsing and resolution for `/d/<token>` root-file resources and `/d/<token>?path=/...pdf` viewer links while preserving existing folder listing; verify with unit tests for root file, root directory, path-query file, missing path, non-PDF target, and malformed or extra-query URLs.
- [x] 1.3 Add a shared provider source-resolution API that returns whether the source is a folder or a single PDF along with resolved provider PDF items, while keeping `validate_source_url` and `list_root_pdfs` folder-only for existing API/RSS callers; verify existing provider, RSS, and feed tests still pass.

## 2. Local PDF input and CLI output modes

- [x] 2.1 Refactor the extractor's download/read, PDF extraction, cleanup, and Markdown rendering into a shared helper so folder and single-PDF paths use identical processing; verify existing extractor tests still cover folder extraction behavior.
- [x] 2.2 Add local PDF source handling: classify non-URL inputs as local paths, require an existing regular `.pdf` file within `MAX_PDF_BYTES`, and read it without requiring provider or proxy configuration; verify with tests for valid local extraction, missing path, directory, non-PDF extension, oversized file, and local input with malformed proxy environment.
- [x] 2.3 Implement output mode selection by input kind in `kpapers-extract`: folder links always treat the second argument as an output directory (including one-PDF folders), while direct provider file links and local PDFs treat it as the exact Markdown output file path with parent-directory creation; verify tests for folder one-PDF/multi-PDF outputs, exact single-file paths, missing parent directories, output path being an existing directory, unwritable paths, failed extraction writing no output, and exit statuses.
- [x] 2.4 Update the CLI usage/help text and `docs/pdf-extractor-cli.md` for provider folder links, provider PDF file links, local PDF paths, input-kind output semantics, local input limits, and container examples with mounted local PDF/output paths; verify `kpapers-extract --help` matches the documented syntax and examples are internally consistent.

## 3. Integration verification

- [x] 3.1 Run `./scripts/check-rust.sh` and verify Rust formatting, Clippy, and all tests pass, including the new provider and extractor cases.
- [x] 3.2 Verify the extractor container entrypoint still accepts the two positional arguments for folder, provider file, and mounted local PDF sources, and that the documented container example aligns with `Dockerfile.extractor`; run a container invocation when Docker is available.

## Workflow follow-up

- Archive the change after review and verification pass.
