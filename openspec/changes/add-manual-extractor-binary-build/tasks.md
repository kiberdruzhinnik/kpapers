# Tasks

## 1. Binary build workflow

- [x] 1.1 Add `.github/workflows/build-extractor-binaries.yml` with only a `workflow_dispatch` trigger and `contents: read` permissions; verify the file has no `push`, `pull_request`, `schedule`, or tag trigger
- [x] 1.2 Add a `fail-fast: false` matrix over `ubuntu-latest`, `windows-latest`, and `macos-latest` that checks out the source, installs the stable Rust toolchain, restores the Cargo cache, and runs `cargo build --release --locked --bin kpapers-extract`; verify with a YAML lint or `actionlint` if available
- [x] 1.3 Upload each platform's binary (`kpapers-extract`, or `kpapers-extract.exe` on Windows) as a separate artifact named by platform with `if-no-files-found: error`; verify the artifact names and paths in the workflow match the build outputs
- [ ] 1.4 Dispatch the workflow on the branch and verify that three artifacts are produced, or record which platform fails and why

## 2. Documentation

- [x] 2.1 Add a section to `docs/pdf-extractor-cli.md` describing how to run the workflow manually and download the artifacts, covering the three platforms and that no releases are created; verify the steps match the workflow's name and artifact names
- [x] 2.2 Document in the same section that `poppler` is not bundled and that without `pdftoppm` on `PATH` vector-graphic regions are skipped; verify the wording matches the behavior in `render_pdf_region`

## 3. Integration check

- [ ] 3.1 Run a downloaded binary on at least one platform without `pdftoppm` against a local PDF and verify Markdown is written; run `openspec validate add-manual-extractor-binary-build --strict` and verify it passes
