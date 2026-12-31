# Proposal

## Why

The Go application already consumes upstream's Go module without patches, yet every native build still compiles `pdf_oxide` from a crates.io source archive with Cargo and Rust. That requires Rust toolchains, musl linkers, committed Cargo lockfiles, custom native build/cache jobs, and BuildKit native-builder stages across four workflows and two Dockerfiles, while upstream already publishes checksum-pinned prebuilt `pdf_oxide` 0.3.82 static libraries for Linux, Windows (MinGW), and macOS on GitHub Releases.

## What Changes

- Download upstream's prebuilt `pdf_oxide` 0.3.82 static FFI libraries from GitHub Releases (`pdf_oxide-go-ffi-<platform>.tar.gz`) and verify them against committed per-platform SHA-256 hashes instead of downloading the crates.io source archive and running Cargo.
- Replace `scripts/build-pdf-oxide-native.sh` with a download-and-verify script that lays out `libpdf_oxide.a` and `pdf_oxide_c/pdf_oxide.h` in the include/library layout the Go build already expects. Delete `scripts/native-pdf-oxide.Cargo.lock`.
- Keep the existing CGo bridge (`pdf_oxide_native` build tag, `pdfoxide` Go module v0.3.82, full text-layout/image/rendering API). Do **not** adopt upstream's `purego` shared-library backend (`CGO_ENABLED=0`), which lacks the word/line/path/image/rendering methods this pipeline uses and loads a glibc-linked shared object at runtime.
- **BREAKING** Switch Linux native builds from musl (`x86_64-unknown-linux-musl`) to glibc (`x86_64-unknown-linux-gnu` prebuilt archive) linked fully statically with CGo and external `-static` linking. Docker and CI test/fuzz containers that link the native library move from `golang:1.27.5-alpine3.25` to a pinned Debian/glibc Go image (`golang:1.27.5-bookworm`). Standalone Linux extractor binaries remain static (zero `DT_NEEDED` entries) but are no longer musl-linked.
- **BREAKING** Switch `Dockerfile.api` and `Dockerfile.extractor` runtime stages from `alpine:3.25` to `FROM scratch`, retaining UID:GID `568:568`, pre-created and pre-owned `/data` or `/output` directories, `SQLITE_TMPDIR`/`TMPDIR` on writable `/data`, embedded TLS roots, exec-form `--healthcheck`, and static binaries. Neither image has a shell or any runtime shared libraries on disk.
- Simplify `Dockerfile.api` and `Dockerfile.extractor` so the glibc builder downloads and verifies the prebuilt `.a` itself (or uses a caller-supplied verified directory), removing the `source-native`/`prebuilt-native` stage split and `PDF_OXIDE_NATIVE_STAGE` build-arg plumbing from Compose and workflows.
- Simplify `ci.yml`, `publish-containers.yml`, `fuzz-smoke.yml`, and `build-extractor-binaries.yml` to remove Cargo/Rust setup, Cargo build caches, native-library build jobs, and artifact hand-offs for a locally compiled `.a`; download and verify the prebuilt archive directly where needed. Keep the standalone extractor matrix (`linux/amd64` glibc-static, `windows/amd64` MinGW static, `macos/arm64`) and static/DLL checks.
- Update operator, CI, testing, and PDF behavior documentation that describes musl linkage, Cargo builds, or Alpine runtime images.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dependency-management`: native `pdf_oxide` provenance changes from crates.io source plus committed Cargo lockfile to upstream GitHub Release static archives plus committed SHA-256 hashes; CI reuse changes from caching compiled native build output to verified prebuilt downloads; Cargo is no longer used anywhere in builds or CI; native Docker builder layer cache requirements are removed or simplified.
- `container-deployment`: runtime base image requirement changes from Alpine with its bundled musl runtime to `scratch` with no runtime packages or libraries. Static-link and writable SQLite temporary storage requirements remain unchanged.

## Impact

- Build/fetch scripts: `scripts/build-pdf-oxide-native.sh` (removed or replaced by `scripts/fetch-pdf-oxide-native.sh`), `scripts/native-pdf-oxide.lock` (repurposed to pin upstream release archive names and SHA-256 digests), `scripts/native-pdf-oxide.Cargo.lock` (deleted). `scripts/check-static-binary.sh` stays unchanged.
- Containers: `Dockerfile.api`, `Dockerfile.extractor` (glibc builder, static CGo link flags, `scratch` runtime), `compose.yaml` (drops `PDF_OXIDE_NATIVE_STAGE` build arg).
- CI: `.github/workflows/ci.yml`, `publish-containers.yml`, `fuzz-smoke.yml`, `build-extractor-binaries.yml`. Test/fuzz `docker run` images change from Alpine to Debian glibc; CI integration image-build and Compose steps stop passing `PDF_OXIDE_NATIVE_STAGE`.
- Native Go code: `internal/pdf/native_version_cgo.go` continues to include `<pdf_oxide_c/pdf_oxide.h>` (provided by the fetch script's layout), so bridge source and `pdf_oxide_native` tags are unchanged. Upstream's prebuilt archive includes extra compiled-in features (`ocr-ort`, `signatures`, `barcodes`, `tsa-client`, `system-fonts`, plus `rendering` and transitive `jpeg2000`) and upstream's own Cargo.lock resolution; the Go application still never invokes OCR and keeps `expectedNativeVersion = "0.3.82"`.
- Windows link flags: omit upstream installer's `-lntoskrnl` so the produced PE binary does not import `ntoskrnl.exe` and continues to pass `check-static-binary.sh`.
- Specs: `openspec/specs/dependency-management` and `openspec/specs/container-deployment` requirements updated via delta specs. `pdf-ingestion` and `cloud-drive-pdf-export` behavior requirements are unchanged (engine stays 0.3.82, in-process rendering and static standalone binaries remain).
- Docs: `docs/ci-workflows.md`, `docs/deployment.md`, `docs/testing.md`, `docs/pdf-extractor-cli.md`, `docs/pdf-behavior.md`, and any container-base or musl references in `docs/deployment.md` / `deploy/truenas` notes.
