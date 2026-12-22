# Proposal

## Why

The PDF extractor (`kpapers-extract`) is only distributed as a `linux/amd64` container image or by building from a Rust checkout. Users on Windows or macOS who want to run it locally must install a Rust toolchain. An on-demand way to produce ready-to-run binaries for common desktop platforms removes that barrier without committing the project to a release process.

## What Changes

- Add a GitHub Actions workflow that runs only when manually dispatched and builds the `kpapers-extract` CLI natively for `linux/amd64`, `windows/amd64`, and `macos/arm64`.
- Upload each platform's binary as a separate workflow artifact. No GitHub Release is created and no automatic trigger (push, tag, schedule, pull request) is added.
- Do not bundle `poppler`. Binaries rely on `pdftoppm` being on `PATH` only for vector-region rendering; without it, extraction continues and those regions are skipped.
- Document the manual binary build, its artifacts, and the optional `pdftoppm` dependency in the extractor CLI guide.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-drive-pdf-export`: add a requirement that the standalone extractor can be built as a CLI binary for three platforms through a manually triggered workflow, and that it works without `pdftoppm`.

## Impact

- New workflow file under `.github/workflows/`.
- `docs/pdf-extractor-cli.md` gains a section on downloading and running the binaries.
- The `container-deployment` spec is unchanged: its amd64-only rule covers published container images, not these binaries.
- No application code changes. `Cargo.toml` and existing workflows are untouched.
