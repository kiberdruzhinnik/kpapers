# Design

## Context

See `proposal.md` — Why. Current state that constrains the approach:

- `ldd target/debug/kpapers-api` already reports only `libgcc_s.so.1`, `libm.so.6`, `libc.so.6`, `ld-linux-x86-64.so.2`. SQLite (`libsqlite3-sys` bundled), mozjpeg (`mozjpeg-sys`), and libwebp (`libwebp-sys`) are compiled in and visible as internal symbols.
- `pdftoppm` is spawned at exactly one site, `src/pdf_processing.rs:558` inside `render_pdf_region`, and a failed spawn returns `None`, so the vector-region path already degrades to "skip".
- `src/pdf_processing.rs:552` is the only production use of `std::env::temp_dir()`. Removing the subprocess removes the last runtime need for `/tmp`.
- `reqwest` resolves to `rustls-tls` → `webpki-roots`; `rustls-native-certs` is absent from `Cargo.lock`.
- The vendored `pdf_oxide` gates rendering behind `feature = "rendering"`, whose deps (`tiny-skia`, `fast_image_resize`, `hayro-jbig2`, `fontdb`) are pure Rust. It bundles `DejaVuSans`, `DejaVuSans-Bold`, and `DroidSansFallbackFull.ttf` via `include_bytes!`.
- `render_page_region(doc, page_num, crop_rect_pt, options)` renders the full page then crops in PDF point space with a bottom-left origin, and `RenderOptions` carries `dpi`, `format`, and an output-raster pixel cap.

## Goals / Non-Goals

**Goals:**

- `readelf -d` on the shipped API and extractor binaries shows no `NEEDED` entries.
- The API and extractor images contain no package manager, no `poppler-utils`, and no CA bundle.
- PDF vector-region rendering is identical in behavior across container and standalone binary.

**Non-Goals:**

- The `web` image keeps Nginx and its shared libraries.
- macOS output stays dynamically linked to `libSystem`; the extractor artifact is expected to use system dylibs there.
- Reducing the Rust crate count or replacing SQLite, mozjpeg, or libwebp.
- Arm64 Linux images; the deployment spec stays `linux/amd64` only.

## Decisions

### Static link with musl `+crt-static`

Build release artifacts for `x86_64-unknown-linux-musl` with `-C target-feature=+crt-static`, using a `.cargo/config.toml` `[target.x86_64-unknown-linux-musl]` block so host tests, Clippy, and fuzzing stay on the default `gnu` target. `cc`-built crates (`libsqlite3-sys`, `mozjpeg-sys`, `libwebp-sys`, `ring`) need a musl C toolchain in the builder, so the Docker builder installs `musl-tools` (which pulls in `musl-dev`) and `.cargo/config.toml` sets `CC_x86_64_unknown_linux_musl=musl-gcc`.

Do not set `linker = "musl-gcc"` for the target. On Debian, `musl-gcc` is a wrapper that adds `-dynamic-linker /lib/ld-musl-x86_64.so.1` and converts rustc's `-static-pie` into a dynamically linked PIE with an `INTERP` segment (it still has no `NEEDED` entries, but requires the musl loader). Leaving the linker at the default `cc` lets rustc link its self-contained musl `crt` objects itself, producing `static-pie` with no `NEEDED` entries and no `INTERP`.

Alternative: `+crt-static` on `x86_64-unknown-linux-gnu`. Rejected — static glibc breaks `getaddrinfo`/NSS and is not a supported configuration. Alternative: `cargo zigbuild`. Rejected as a new tool dependency when `musl-gcc` suffices.

### In-process rasterization through `pdf_oxide`'s `rendering` feature

Enable `features = ["jpeg2000", "rendering"]` on `pdf_oxide` and replace the subprocess with `rendering::render_page_region`, reusing the `&PdfDocument` the caller already holds instead of re-parsing the bytes per figure. The existing `crop` tuple is `(x0, y0, x1, y1)` in PDF points with a bottom-left origin, while `render_page_region` expects `(x, y, width, height)`, so the caller converts it and subtracts the media-box origin; the temp directory, stdin pipe, and manual pixel crop are deleted, and `RenderOptions` enforces its own raster cap.

Output format: `ImageFormat::Png`. `render_page_region` crops the full-page raster through `image::load_from_memory`, so a `RawRgba8` render cannot be cropped by it; it returns PNG bytes, which the caller decodes into `DynamicImage`. This carries the same encode/decode cost as the `pdftoppm -png` path it replaces, with no raw-pixel conversion step to maintain.

Set `options.render_annotations = false`. With annotations enabled, `pdf_oxide` calls `doc.get_annotations(page)` → `get_page_ref(page)`, which fails with `Invalid PDF: Pages node missing Kids` on the russian-list fixture even though page text and rendering otherwise work. The old `pdftoppm` output did not include annotations either, so disabling them preserves the existing behavior and avoids a render-time page-tree walk. Preserve the old `4_000_000` output-pixel cap with `options.max_output_pixels` plus a pre-render `render_budget_allows_page` check on the full media box, because `render_page_region` allocates the full page before cropping.

`fontdb::load_system_fonts()` finds nothing in a scratch image, so rendering falls back to the bundled DejaVu/CJK fonts. This is the reason the image can drop system font packages without regressing text.

### `FROM scratch` runtime image

The runtime stage copies only the static binary. Keep `USER 568:568` (numeric, no `/etc/passwd` needed) and `ENV DATABASE_URL=...`, `VOLUME ["/data"]`, and the existing `HEALTHCHECK` that execs the same binary with `--healthcheck`. TLS roots come from `webpki-roots`, so `ca-certificates` is removed. Because `scratch` has no `RUN`, the builder creates an empty `/data` (API) or `/output` (extractor) directory and the runtime copies it with `COPY --from=builder --chown=568:568` so the mount point is owned by the runtime UID.

Alternatives: `debian:bookworm-slim` without poppler — keeps a C runtime and package metadata for no benefit; `distroless/static` — adds a CA bundle we do not need.

### Windows `+crt-static` for the extractor

Set `RUSTFLAGS="-C target-feature=+crt-static"` for the `windows-amd64` matrix entry in the manual binary-build workflow (empty for Linux/macOS entries) so the `x86_64-pc-windows-msvc` artifact does not require `VCRUNTIME140.dll`/`MSVCP140.dll`. The `cc` crate reads the `crt-static` target feature and compiles bundled C sources (`libsqlite3-sys`, `mozjpeg-sys`, `libwebp-sys`, `ring`) with `/MT`.

### Verification gate

`scripts/check-static-binary.sh` fails when a shipped binary gains a dynamic dependency: for ELF binaries `readelf -d` must report no `NEEDED` entries and `readelf -l` no program interpreter; for PE binaries `objdump -p` (or `llvm-objdump -p`) must list only allowlisted Windows system DLLs and must reject CRT/runtime DLLs (`vcruntime*`, `msvcp*`, `ucrtbase.dll`, `api-ms-win-crt-*`, MinGW runtime DLLs). The same script scans `src/` for `Command::new` or `process::Command` outside `#[cfg(test)] mod` blocks (including external `cfg(test)` module files), so the poppler path cannot silently return. The integration job in `ci.yml` extracts both binaries from the built API and extractor images and runs the script on them.

## Risks / Trade-offs

- [Rasterized vector regions differ from poppler output, breaking `pdf-image-extraction` fixtures] → Re-baseline with the in-process renderer, review diffs as images rather than byte comparison, and record the new output as canonical in `docs/pdf-behavior.md`.
- [A `-sys` crate fails to build against musl] → `mozjpeg-sys`/`libwebp-sys` are the likely candidates; fallback is replacing `caesium` with a pure-Rust JPEG encoder, or keeping `libcaesium` on a glibc build and documenting the exception.
- [Scratch image has no `/tmp`, surprising a future code path] → Today only the removed subprocess used it; add a note to the deployment docs and prefer in-memory or `/data`-relative temp files.
- [musl DNS ignores `nsswitch.conf`] → Resolution uses `/etc/resolv.conf`, which the container runtime injects; document the limitation for hosts that rely on NSS plugins.
- [No `/etc/localtime` in scratch, so local-time conversion falls back to UTC] → The application stores and renders UTC; verify scheduled refresh timestamps are unaffected.
- [Binary size grows from static libc plus ~5 MB of bundled fallback fonts] → Accepted for self-containment; note the size change in the extractor CLI guide.
- [No shell in the image complicates incident debugging] → The `--healthcheck` subcommand and structured logs remain the supported diagnostics; document `docker cp` / `kubectl debug` as the escape hatch.

## Migration Plan

1. Add the musl target configuration and build the API and extractor for `linux/amd64`; confirm `readelf -d` reports no `NEEDED` entries.
2. Swap `render_pdf_region` to the in-process renderer and re-baseline the image-extraction fixtures.
3. Switch `Dockerfile.api` and `Dockerfile.extractor` to `scratch`; drop `poppler-utils` from `ci.yml` and `fuzz-smoke.yml`.
4. Add `+crt-static` to the Windows extractor build and verify with `objdump -p`.
5. Add the dynamic-dependency and subprocess guards, then update `docs/pdf-extractor-cli.md`, `docs/deployment.md`, and `docs/ci-workflows.md`.

Rollback is a revert of the change: the renderer swap has no feature flag, and the previous image tag remains deployable. Operators on a rollback regain the `poppler-utils` prerequisite, so the revert also restores the apt install lines.
