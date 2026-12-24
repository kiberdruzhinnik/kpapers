# Tasks

## 1. Static build configuration

- [x] 1.1 Add `.cargo/config.toml` with a `[target.x86_64-unknown-linux-musl]` block setting `-C target-feature=+crt-static`, leaving the default host target untouched so `cargo test`, Clippy, and fuzzing keep using `gnu`; verify `cargo build --release --target x86_64-unknown-linux-musl --bin kpapers-api` succeeds and `readelf -d target/x86_64-unknown-linux-musl/release/kpapers-api | grep NEEDED` prints nothing.
- [x] 1.2 Install the musl C toolchain in the `Dockerfile.api` builder stage and export `CC_x86_64_unknown_linux_musl=musl-gcc` so `libsqlite3-sys`, `mozjpeg-sys`, `libwebp-sys`, and `ring` compile; verify the image build completes and the produced `kpapers-api` reports no `NEEDED` entries.
- [x] 1.3 Confirm the static binary runs outside the builder: copy it to a clean container without a C library and verify `kpapers-api --healthcheck` and a database open against `/data` both behave as before.

## 2. In-process vector rendering

- [x] 2.1 Enable `pdf_oxide` features `["jpeg2000", "rendering"]` in `Cargo.toml`; verify `cargo check --all-targets` succeeds and `cargo tree -e normal | grep -E 'tiny-skia|fast_image_resize|hayro-jbig2|fontdb'` shows the rendering deps with no new `-sys` crate.
- [x] 2.2 Replace the `pdftoppm` body of `render_pdf_region` with `pdf_oxide::rendering::render_page_region` using `dpi: 150` and `ImageFormat::Png`, converting the `(x0, y0, x1, y1)` crop to a media-relative `(x, y, width, height)` rect and reusing the caller's `&PdfDocument`, delete the temp-directory, stdin-pipe, and manual pixel crop code, and drop the unused `std::process` and `std::io::Write` imports; verify `grep -rn 'Command::new' src` finds only test modules.
- [x] 2.3 Add unit tests covering the crop tuple conversion to a media-relative `(x, y, width, height)` rect, and the non-positive-size and oversized-page cases; verify `cargo test pdf_processing` passes.
- [x] 2.4 Re-baseline the `tests/fixtures/pdf-image-extraction` outputs against the in-process renderer and review the changed regions as images rather than byte diffs; verify `cargo test --test pdf_image_examples` passes and `docs/pdf-behavior.md` states which renderer produces vector-region images.
- [x] 2.5 Update `docs/pdf-extractor-cli.md` to describe in-process vector rendering and remove the `poppler` prerequisite; verify that running the documented command on a sample PDF produces Markdown with rendered regions and that no `pdftoppm` or `poppler` instruction remains in the guide.

## 3. Runtime images

- [x] 3.1 Rewrite the `Dockerfile.api` runtime stage as `FROM scratch`, copying only the static binary while keeping `USER 568:568`, `ENV DATABASE_URL`, `VOLUME ["/data"]`, `EXPOSE 8080`, and the `--healthcheck` `HEALTHCHECK`, and remove the `ca-certificates` and `poppler-utils` install; verify the image builds, the container starts, the health check passes, and a request to `/` is served.
- [x] 3.2 Make the same `scratch` change in `Dockerfile.extractor` and confirm the container exports a PDF containing vector graphics when given a mounted local PDF path.
- [x] 3.3 Remove the `poppler-utils` apt install from `.github/workflows/ci.yml` and `.github/workflows/fuzz-smoke.yml`; verify the Rust, image-build, and fuzz-smoke jobs pass without any package install step.
- [x] 3.4 Update `docs/deployment.md` and `docs/ci-workflows.md` for the static-image build and the absence of runtime packages; verify every documented build and run command executes as written.

## 4. Windows extractor artifact

- [x] 4.1 Add `+crt-static` for `x86_64-pc-windows-msvc` to `.github/workflows/build-extractor-binaries.yml`; verify a manual workflow run produces `kpapers-extract.exe` whose `objdump -p` import list contains no `VCRUNTIME140.dll` or `MSVCP140.dll`. Verified in manual run 51642267367: the Windows artifact imports only system DLLs and passes `scripts/check-static-binary.sh`; the Linux artifact now builds with `x86_64-unknown-linux-musl` too.
- [x] 4.2 Update the Windows section of `docs/pdf-extractor-cli.md` to remove the Visual C++ Redistributable prerequisite; verify the guide no longer instructs users to install a runtime.

## 5. Guards and integration

- [x] 5.1 Add `scripts/check-static-binary.sh` that fails when a shipped binary has dynamic dependencies (`readelf -d`/`objdump -p`) or when `src/` outside test modules spawns a subprocess, and wire it into `.github/workflows/ci.yml`; verify it passes on the new artifacts and fails when pointed at a dynamic `kpapers-api` build.
- [x] 5.2 Run the API image against the fixture PDFs in `docs/examples/pdf-image-extraction` and compare the emitted Markdown with the documented example; verify rendered inline images are present and the structure matches.
- [x] 5.3 Run `cargo clippy --all-targets -- -D warnings`, `cargo test`, and a short `FUZZ_SMOKE_SECONDS=60 ./scripts/fuzz-smoke.sh`; verify all pass on the musl release build and the host target. Verified by PR #75 CI (`Rust checks`, `Parser and PDF fuzzing`, and the musl release image builds in `Browser and RSS integration`).
- [x] 5.4 Run `openspec validate make-api-binary-self-contained --strict` and verify it passes.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Confirm the previous image tag remains pullable as the rollback path.
