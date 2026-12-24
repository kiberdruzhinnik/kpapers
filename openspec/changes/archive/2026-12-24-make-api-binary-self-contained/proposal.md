# Proposal

## Why

The API and extractor binaries still depend on external native artifacts at runtime. `ldd` on the built binary shows `libc.so.6`, `libm.so.6`, `libgcc_s.so.1`, and the glibc loader, and the API spawns `pdftoppm` from `poppler-utils`, which drags a whole shared-object tree (`libpoppler`, `libfreetype`, `libfontconfig`, `libnss3`, `libopenjp2`, `liblcms2`) into the image. That makes deployments depend on the host's C runtime and on an apt package, and it turns a single missing library or binary into a silent feature loss.

The Rust crate graph is not the problem: SQLite, mozjpeg, and libwebp are already compiled into the ELF. Only the C runtime layer and the poppler subprocess remain, so a self-contained build is now a small, well-bounded change.

## What Changes

- Build the API and extractor as fully static `linux/amd64` binaries (musl target with `crt-static`), so the executable has no `NEEDED` shared objects and runs with no system C library.
- Replace the `pdftoppm` subprocess with the vendored `pdf_oxide` in-process page renderer (`rendering` feature), removing the only runtime executable dependency.
- Ship the API and extractor images `FROM scratch` with no package manager, no `poppler-utils`, and no `ca-certificates` (TLS roots are already embedded through `webpki-roots`).
- Build the Windows extractor binary with `+crt-static`, so it no longer requires `VCRUNTIME140.dll` or `MSVCP140.dll`.
- Add a verification check that fails when the shipped binaries gain a dynamic library dependency or a new subprocess dependency.
- **BREAKING**: Vector-graphic regions in extracted PDFs are now rendered in-process. Rasterized fixture output can differ from the poppler-based output and must be re-baselined.

Out of scope: the `web` container (Nginx images keep their own shared libraries), macOS dylib linkage (system libraries are always dynamic on that platform), and reducing the number of Rust crates.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-drive-pdf-export`: the "Run standalone extractor binaries without poppler" requirement is replaced by in-process vector-region rendering, so no `pdftoppm`/`poppler` prerequisite exists on any host.
- `container-deployment`: adds a requirement that the API and extractor images are self-contained, carrying no external shared libraries and requiring no system packages at runtime.

## Impact

- `src/pdf_processing.rs`: `render_pdf_region` and its `render_figures` caller; `std::process` usage is removed.
- `Cargo.toml`: `pdf_oxide` gains the `rendering` feature; the build gains a musl target configuration.
- Build files: `Dockerfile.api`, `Dockerfile.extractor`, `.github/workflows/ci.yml`, `.github/workflows/fuzz-smoke.yml`, `.github/workflows/build-extractor-binaries.yml`, and a new `.cargo/config.toml`.
- Docs: `docs/pdf-extractor-cli.md` (poppler prerequisite), `docs/deployment.md`, `docs/ci-workflows.md`.
- Tests: `pdf-image-extraction` fixtures and `tests/pdf_image_examples.rs` may need re-baselined raster output.
- Binary size grows from statically linked libc and from the bundled DejaVu/CJK fallback fonts that in-process rendering uses.
