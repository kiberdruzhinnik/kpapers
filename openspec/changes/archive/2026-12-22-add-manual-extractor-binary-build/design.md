# Design

## Context

See proposal.md for motivation. The extractor is the `kpapers-extract` binary in `src/bin/kpapers-extract.rs`, built from the single `kpapers-api` crate with a path-patched vendored `pdf_oxide`. Existing workflows (`ci.yml`, `fuzz-smoke.yml`) use `actions/checkout@v4`, `dtolnay/rust-toolchain@stable`, and `Swatinem/rust-cache@v2`; `fuzz-smoke.yml` already has a `workflow_dispatch` trigger. The only runtime native tool is `pdftoppm`, spawned in `render_pdf_region` (`src/pdf_processing.rs`); a failed spawn returns `None`, so extraction degrades gracefully.

## Goals / Non-Goals

**Goals:**
- Produce one downloadable binary per target from a manual run, using the same build flags as the container (`--release --locked --bin kpapers-extract`).
- Keep the workflow isolated: no new triggers, no changes to existing workflows or application code.

**Non-Goals:**
- Bundling or fetching `poppler` (cost and GPL redistribution concerns were weighed and deferred).
- Creating GitHub Releases, checksums, signing, archives with installers, or arm64 builds for Linux/Windows or amd64 for macOS.
- Cross-compilation or changes to the amd64-only container policy.
- Statically linking the Windows C runtime or adding a smoke-test step to the workflow.

## Decisions

- **New file `.github/workflows/build-extractor-binaries.yml` with `workflow_dispatch` only.** Isolation from `publish-containers.yml` keeps the container release path and its amd64-only spec untouched. Alternative: a manual input on the publish workflow; rejected because it couples two unrelated outputs.
- **Native runners in a matrix**: `ubuntu-latest` (linux amd64), `windows-latest` (windows amd64), `macos-latest` (macos arm64, Apple Silicon runner). Alternative: cross-compile everything from Linux; rejected because native build avoids linker and C-dependency setup for crates such as `libcaesium`.
- **`fail-fast: false`** so a failure on one platform, the most likely being Windows or macOS where the build is unverified, does not hide results from the others.
- **Build with `cargo build --release --locked --bin kpapers-extract`**, with `rust-cache`, mirroring the Dockerfile and CI. Upload `target/release/kpapers-extract` (`.exe` on Windows) with `actions/upload-artifact@v4`, named by platform, with a short retention period and `if-no-files-found: error`.
- **Do not bundle poppler.** The existing soft-fail in `render_pdf_region` already defines the no-poppler behavior, so no code change is needed. Behavior is documented in `docs/pdf-extractor-cli.md`.
- **`container-deployment` spec is not modified.** Its amd64-only rule is scoped to published container images; the new requirement lives in `cloud-drive-pdf-export`.
- **Minimal permissions**: `contents: read`.

## Risks / Trade-offs

- [Dependencies may not build on Windows or macOS (`libcaesium`, `pdf_oxide`, `jpeg2000` feature)] → Treat the first dispatch as the verification; fix per platform in a follow-up. `fail-fast: false` isolates failures.
- [Binaries without `pdftoppm` silently omit vector regions, producing output that differs from the container] → State this in the CLI guide and spec.
- [The Windows binary links the C runtime dynamically; a host without the Visual C++ Redistributable cannot start it (`VCRUNTIME140.dll` missing, exit `0xC0000135`), as observed on a clean Windows machine] → Document the prerequisite in the CLI guide. Static linking (`-C target-feature=+crt-static`) would remove it but is deferred as a non-goal here.
- [The pdftoppm-installed rendering path is not exercised by the build workflow or the manual check] → Accepted; the path is existing application behavior, covered by `tests/pdf_image_examples.rs`.
- [Artifacts are unsigned and expire] → Acceptable for a manual convenience build; releases and signing are non-goals.
- [Reintroducing a multi-platform matrix the team previously dropped for images] → Scope is limited to an opt-in workflow with no release commitment.

## Migration Plan

Merge the workflow and docs; no data or runtime migration. Roll back by deleting the workflow file and the documentation section.
