# Design

## Context

See `proposal.md` for motivation. Today `scripts/build-pdf-oxide-native.sh` compiles crates.io `pdf_oxide` 0.3.82 with features `jpeg2000,rendering` and a committed Cargo.lock into `libpdf_oxide.a` (musl on Linux, MinGW GNU on Windows, native on macOS). Dockerfiles have a `source-native` (Rust/Alpine) and a `prebuilt-native` (host-staged `.pdf-oxide-native-prebuilt/`) stage selected by `PDF_OXIDE_NATIVE_STAGE`. `ci.yml`, `fuzz-smoke.yml`, and `publish-containers.yml` each build or restore that `.a` in a `native-pdf-oxide` Cargo job, upload it as a `pdf-oxide-linux-musl` artifact, and run native Go tests or fuzz targets inside `golang:1.27.5-alpine3.25` linked with `musl` external static flags. `build-extractor-binaries.yml` builds the native library separately for Linux musl, Windows `x86_64-pc-windows-gnu` (MSYS2 MinGW), and macOS `aarch64-apple-darwin`.

The Go bridge uses the CGo backend exclusively (`//go:build pdf_oxide_native && cgo` in `internal/pdf/bridge_native.go`, `native_version_cgo.go`, `glyph_recovery.go`, and native tests; `bridge_stub.go` otherwise). `native_version_cgo.go` includes `<pdf_oxide_c/pdf_oxide.h>` and calls `pdf_oxide_version()` and `pdf_oxide_set_log_level(0)`. `internal/pdf/document.go` pins `expectedNativeVersion = "0.3.82"`.

Facts verified empirically during exploration against upstream v0.3.82 release assets and the local Go module cache:
- Upstream release `v0.3.82` publishes `pdf_oxide-go-ffi-{linux-amd64,linux-arm64,darwin-amd64,darwin-arm64,windows-amd64}.tar.gz` plus `.sha256` files. Tarball layout is `lib/<goos>_<goarch>/libpdf_oxide.a` and `include/pdf_oxide.h` (flat filename, not `pdf_oxide_c/pdf_oxide.h`).
- Upstream builds those archives in `release.yml` on `ubuntu-22.04` (Linux target `x86_64-unknown-linux-gnu`), cross-compiles Windows `x86_64-pc-windows-gnu` with Rust 1.100.1 and `x86_64-w64-mingw32-gcc` (and runs `scripts/check_mingw_library.py`), and passes `--features ocr-ort,rendering,signatures,barcodes,tsa-client,system-fonts` (default features `icc,legacy-crypto,office` also on). `hayro_jpeg2000` symbols are present in the Linux `.a`, and `pdf_render_page*` symbols exist. Upstream's workspace `Cargo.lock` resolves dependencies, not kparsers's `scripts/native-pdf-oxide.Cargo.lock`.
- Linux `.a` is glibc-linked (`gnu_get_libc_version`, `readdir64`, `lseek64`, `mmap64`). Linking it with `musl-gcc -static` failed. Linking `cmd/kpapers-extract` on glibc both dynamically and fully statically (`-linkmode external -extldflags "-static -lstdc++"`) succeeded; the static binary had zero `NEEDED`/interpreter entries (passed `scripts/check-static-binary.sh`) and extracted a 10-page fixture PDF. `go test -count=1 -tags pdf_oxide_native,netgo,osusergo ./internal/pdf` against the prebuilt `.a` passed in 72s.
- Cross-linking `kpapers-extract.exe` on Linux with `x86_64-w64-mingw32-gcc` against the prebuilt Windows `.a` succeeded, but upstream's installer LDFLAGS include `-lntoskrnl`, which caused the binary to import `ntoskrnl.exe` and fail `check-static-binary.sh`. Omitting `-lntoskrnl` linked cleanly and passed `check-static-binary.sh`.
- Upstream's shared `.so` (`pdf_oxide-go-ffi-shared-linux-amd64`) has `DT_NEEDED` for `libc.so.6`, `libgcc_s.so.1`, and `ld-linux-x86-64.so.2` (up to `GLIBC_2.35`). Upstream's `purego` backend (`pdf_oxide_purego.go`, `//go:build !cgo`) lacks `ExtractTextLines`, `ExtractWords`, `ExtractPaths`, `Images`, `PageInfo`, and `RenderPageWithOptions` (it has `ExtractChars`, `ExtractStructured`, `Annotations`, `ToMarkdown`).
- kparsers Go production code does not call `os.UserHomeDir` or `os/user`, imports `golang.org/x/crypto/x509roots/fallback` in both `cmd/kpapers-api` and `cmd/kpapers-extract`, already builds with `netgo,osusergo`, uses `kpapers-api --healthcheck` in exec-form Docker `HEALTHCHECK`, and sets `SQLITE_TMPDIR=/data` and `TMPDIR=/data`. Nothing in scripts or CI runs `docker exec ... sh` inside the API or extractor containers.

## Goals / Non-Goals

**Goals:**
- Eliminate Cargo/Rust compilation and Rust toolchain stages from local builds, Dockerfiles, and all GitHub Actions workflows while keeping the full CGo `pdfoxide` API in use.
- Keep shipped API, extractor image, and standalone extractor binaries statically linked (zero `NEEDED` shared objects on ELF, no non-system DLLs on Windows) and verified by the unchanged `scripts/check-static-binary.sh`.
- Produce self-contained `FROM scratch` API and extractor images running as UID:GID `568:568` with working healthchecks, TLS roots, SQLite temp spill, in-process rendering, and mounted `/data` or `/output` writes.
- Preserve supply-chain integrity with committed SHA-256 digests for every downloaded prebuilt archive, independent of upstream's same-origin `.sha256` sidecar file or the `cmd/install` cache state.
- Keep Docker builds self-contained (`docker build` or `docker compose build` works from a clean checkout with no host pre-staging step).

**Non-Goals:**
- Switching to `purego` or `CGO_ENABLED=0` or shipping `libpdf_oxide.so` / `pdf_oxide.dll` at runtime.
- Upgrading `pdf_oxide` beyond 0.3.82, bumping `extractionPipelineRevision`, or intentionally changing extracted text/goldens (goldens are re-checked; any unexpected diff is treated as a regression to investigate, not blindly re-baselined).
- Changing build tags on the Go bridge (`pdf_oxide_native`) or the Hunspell spell-correction logic.
- Adding `linux/arm64` container image variants (publish matrix remains `linux/amd64` per `container-deployment`). Supporting `linux/arm64` in the fetch script's platform table is optional and harmless for local Apple Silicon Linux builds if pinned.

## Decisions

### Decision 1: Use prebuilt static `.a` with CGo, not shared `.so` with purego

Choose upstream `pdf_oxide-go-ffi-<platform>.tar.gz` static archives linked through the existing CGo bridge.

**Alternatives considered:**
- *Shared `.so` / `.dll` with purego (`cmd/install -shared`, `PDF_OXIDE_LIB_PATH`)*: rejected. It cannot compile kparsers's extraction bridge because purego v0.3.82 omits `ExtractTextLines`, `ExtractWords`, `ExtractPaths`, `Images`, `PageInfo`, and rendering, and `native_version_cgo.go` calls C directly. It also loads a glibc-linked `.so` at runtime (incompatible with musl and `scratch` images) and adds a non-system runtime library/DLL dependency, breaking the static-binary and DLL policies.
- *Keep building musl `.a` from source ourselves, only cache better*: rejected because the user explicitly wants prebuilt upstream binaries instead of building locally, and upstream publishes no musl static `.a` (its musl tarball contains `pdf-oxide` CLI and MCP binaries only).

### Decision 2: Accept glibc fully static linking (`x86_64-unknown-linux-gnu` archive + `-extldflags "-static"`) instead of musl

Upstream's Linux `.a` targets glibc, so link it with glibc `gcc` on a pinned Debian bookworm builder (`golang:1.27.5-bookworm`) and `-ldflags='-linkmode external -extldflags "-static"'` (with `-lstdc++` included in external link flags if not already supplied by `go-hunspell`'s own `#cgo LDFLAGS` — implementation verifies minimal sufficient set on Debian bookworm). Keep `CGO_ENABLED=1` and tags `pdf_oxide_native,netgo,osusergo`.

A glibc static binary has no ELF `DT_NEEDED` and no `PT_INTERP`, so it runs on `FROM scratch` (and passed `check-static-binary.sh` and real PDF extraction in our probe). We do **not** switch to dynamically linked glibc binaries, because `container-deployment` requires static binaries with no runtime shared objects.

**Alternatives considered:**
- *glibc dynamically linked binary on Debian slim/distroless runtime*: rejected — violates static-binary spec and reintroduces glibc loader and `libc.so.6` runtime dependencies.
- *Keep Alpine builder with `gcompat` or musl*: rejected — prebuilt `.a` references glibc-specific symbols (`gnu_get_libc_version`, `readdir64`, `lseek64`) that musl does not provide, and `gcompat` is not a static-link solution.

### Decision 3: Runtime stages use `FROM scratch` with only binary, pre-owned directories, and existing env

Both `Dockerfile.api` and `Dockerfile.extractor` end with `FROM scratch AS runtime` (no base packages, shell, libc files, or certs on disk):
- Builder (on `golang:1.27.5-bookworm`, which already ships `gcc` and `g++`) creates `/data-dir` (API) or `/output-dir` (extractor).
- `COPY --from=builder --chown=568:568 /data-dir /data` (or `/output`) creates the directory owned by `568:568` even before a volume is mounted (important for unmounted runs and initial Docker named-volume population).
- `USER 568:568` (numeric, so `osusergo` never needs `/etc/passwd`).
- API keeps `ENV DATABASE_URL=...`, `SQLITE_TMPDIR=/data`, `TMPDIR=/data`, `GIN_MODE=release`, `VOLUME ["/data"]`, `EXPOSE 8080`, `HEALTHCHECK ... CMD ["/usr/local/bin/kpapers-api", "--healthcheck"]` (exec form, no shell), and `CMD ["/usr/local/bin/kpapers-api"]`.
- Extractor keeps `VOLUME ["/output"]` and `ENTRYPOINT ["/usr/local/bin/kpapers-extract"]`.
- Both images copy upstream's `LICENSE-MIT`, `LICENSE-APACHE`, and `NOTICE` from the fetch script output to `/licenses/pdf_oxide/` so static MIT/Apache-2.0 redistribution carries the upstream license texts without needing any base-OS files.
- TLS verification uses the compiled-in `x509roots/fallback` pool; DNS resolution uses the pure-Go `netgo` resolver; PDF rendering runs inside `libpdf_oxide.a`.

**Alternative considered:** `gcr.io/distroless/static-debian12` — provides a nonroot user and CA certs, but is an external base-image pull and unnecessary given embedded roots and numeric UID; `scratch` is minimal and matches the requested direction.

### Decision 4: Fetch script with committed SHA-256 pins and normalized output layout

Add `scripts/fetch-pdf-oxide-native.sh` (replacing and deleting `scripts/build-pdf-oxide-native.sh`) and rewrite `scripts/native-pdf-oxide.lock` as key/value metadata containing:
- `version=0.3.82` (release tag `v0.3.82`)
- per-platform archive filenames (`linux-amd64`, `windows-amd64`, `darwin-arm64`, plus `darwin-amd64` for macOS Intel parity) and committed SHA-256 digests computed from upstream's published assets (cross-checked against the `.sha256` files once at authoring time).

Script behavior:
- Inputs: platform selector (defaults to host/target platform, overridable via env/flag, e.g. `PDF_OXIDE_PLATFORM=linux-amd64` for cross-compiles) and `PDF_OXIDE_OUTPUT_DIR` (default `.tmp/pdf-oxide-native`).
- Downloads `https://github.com/yfedoseev/pdf_oxide/releases/download/v<version>/<asset>` to a temp dir with `curl --fail --location --silent --show-error` (and retry flags), computes SHA-256 with `sha256sum` or `shasum -a 256` (portable across Linux/macOS/Git Bash — existing build script uses `sha256sum`, on Windows MSYS2/Git Bash `sha256sum` exists; macOS runners have `sha256sum` via coreutils or `shasum -a 256`, so support either), and compares against the committed digest from the lock file. Refuse `-k`/insecure TLS.
- Verifies before extraction and checks expected member names; extracts into a staging dir and normalizes output to:
  - `<OUTPUT_DIR>/lib/libpdf_oxide.a` (uniform flat `lib/` path so existing `CGO_LDFLAGS` work unchanged for every OS)
  - `<OUTPUT_DIR>/include/pdf_oxide_c/pdf_oxide.h` (so `native_version_cgo.go` compiles unmodified)
  - `<OUTPUT_DIR>/LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE` (license texts travel with the binary distribution; image binaries are static so consider whether license files need to ship in `/` — see Risks)
  - `<OUTPUT_DIR>/build-info.txt` recording version, platform asset name, archive SHA-256, and extracted `.a`/header SHA-256s for idempotent cache validation.
- Validates cache/output reuse by re-checking archive SHA-256 (or cached archive digest metadata plus presence of non-empty `.a`, header, and required symbol `pdf_document_extract_text_lines` via `nm` when available) so tampered or stale cached directories are rejected or re-fetched.

**Alternative considered:** calling `go run github.com/yfedoseev/pdf_oxide/go/cmd/install@v0.3.82` — rejected because it trusts `.sha256` fetched from the same release URL rather than a committed repo digest, caches in per-user home dirs (`os.UserCacheDir`), checks out `lib/<goos>_<goarch>/libpdf_oxide.a` and `include/pdf_oxide.h` paths that do not match our build layout, and on Windows `printEnv` emits `-lntoskrnl` and `set` syntax.

### Decision 5: Dockerfiles fetch the prebuilt `.a` in the glibc Go builder; drop `PDF_OXIDE_NATIVE_STAGE` plumbing

Each Dockerfile has two stages:
1. `FROM golang:1.27.5-bookworm AS builder`: `apt-get update && apt-get install --no-install-recommends -y curl ca-certificates` (note: builder may install CA certs/curl; runtime stays `scratch` and installs nothing), `go mod download`, run `scripts/fetch-pdf-oxide-native.sh` to `/native` (or copy a caller-provided native dir only if needed — default self-contained fetch keeps local and CI builds identical), then `CGO_ENABLED=1` + `CGO_CFLAGS="-I/native/include"` + `CGO_LDFLAGS` (Linux: `-Wl,--start-group /native/lib/libpdf_oxide.a -lm -lpthread -ldl -lrt -lutil -Wl,--end-group` plus `-lstdc++` if required) + `CGO_LDFLAGS_ALLOW='-Wl,.*'` `go build -trimpath -tags pdf_oxide_native,netgo,osusergo -ldflags='-linkmode external -extldflags "-static"'`, run `./scripts/check-static-binary.sh` and `mkdir` the output dir.
2. `FROM scratch AS runtime` as described in Decision 3.

Remove `ARG PDF_OXIDE_NATIVE_STAGE`, `source-native`, `prebuilt-native`, and `.pdf-oxide-native-prebuilt` staging from Dockerfiles, `compose.yaml`, and CI workflows. Because `.dockerignore` does not ignore `.pdf-oxide-native-prebuilt`, removing it also keeps Docker build contexts small. Retain existing BuildKit `type=gha,scope=api` / `scope=extractor` cache settings in workflows as ordinary layer caches (their `native-builder` layer references disappear).

### Decision 6: Simplify GitHub Actions to verified prebuilt downloads without Cargo

- **Common pattern**: where a job links `pdf_oxide` (native Go test job, fuzz job, standalone extractor matrix), run the fetch script on the runner or in the job's glibc container, optionally using `actions/cache` for the downloaded archive keyed by OS/target and hash of `scripts/native-pdf-oxide.lock`. Keep `scripts/fetch-pdf-oxide-native.sh` checksum verification on every run even on a cache hit. This removes the dedicated `native-pdf-oxide` Cargo job, `actions/upload-artifact`/`download-artifact` of `pdf-oxide-linux-musl`, `dtolnay/rust-toolchain` setup, `musl-tools` on Linux, `llvm-tools-preview` on macOS, and Rust toolchain cache keys.
- **`ci.yml` native test and golden job**: instead of `docker run ... golang:1.27.5-alpine3.25 apk add ...` linking musl, either run `go test` directly on the `ubuntu-latest` runner (glibc) with fetched `/tmp/.../lib` + `CGO_LDFLAGS`, or run in `golang:1.27.5-bookworm` (`apt-get` build tools are preinstalled). Running directly on `ubuntu-latest` avoids `docker run` container flags, GOCACHE permission issues, and `apk` network variance — keep `setup-go` Go 1.27.5 and `scripts/check-go.sh` freshness gate as-is. Native tests continue with `-tags pdf_oxide_native,netgo,osusergo ./...`. Remove `needs: native-pdf-oxide` and artifact download steps; subsequent Docker image builds in `ci.yml` drop `PDF_OXIDE_NATIVE_STAGE=prebuilt-native` build-args and `.pdf-oxide-native-prebuilt` context prep.
- **`fuzz-smoke.yml`**: drop its `native-pdf-oxide` job; run the fetch script and `scripts/fuzz-smoke.sh` on `ubuntu-latest` (or in `golang:1.27.5-bookworm`) with `GO_FUZZ_TAGS=pdf_oxide_native,netgo,osusergo`. Keep `scripts/fuzz-smoke.sh` itself unchanged (it already just invokes `go test -fuzz`).
- **`publish-containers.yml`**: drop its `native-pdf-oxide` job, artifact download, and `PDF_OXIDE_NATIVE_STAGE` build-arg; keep matrix image selection, `linux/amd64` only, BuildKit scopes, and Trivy scans.
- **`build-extractor-binaries.yml`**: keep the 3-entry matrix and `workflow_dispatch` trigger and artifact names, and `fail-fast: false`.
  - `linux-amd64`: `runs-on: ubuntu-latest`, fetch `linux-amd64` `.a` to `$RUNNER_TEMP/pdf-oxide-native`, build with `CGO_ENABLED=1` and external `-static` link flags, run `check-static-binary.sh`. Verify ELF `INTERP`/`NEEDED` check passes on `ubuntu-latest` glibc static link (already verified on Debian/Ubuntu glibc in probe).
  - `windows-amd64`: keep `windows-latest` with MSYS2 `MINGW64` toolchain (or build with Git Bash bash shell + `CC=x86_64-w64-mingw32-gcc`, `CXX=x86_64-w64-mingw32-g++`); fetch `windows-amd64` `.a` via script (MSYS2 has `curl`, `tar`, `sha256sum`, `python`); link with `CGO_LDFLAGS` modeled on the verified probe: `-Wl,--start-group <lib>/libpdf_oxide.a -Wl,--end-group -static-libgcc -static -lws2_32 -luserenv -lbcrypt -ladvapi32 -lcrypt32 -lsynchronization -lntdll -lkernel32 -lole32 -lshell32` (plus `-lstdc++` via extldflags as needed, **no `-lntoskrnl`**). Run `check-static-binary.sh` on the `.exe` so any new non-system DLL fails CI.
  - `macos-arm64`: `runs-on: macos-15`, fetch `darwin-arm64` `.a`, link with `-framework Security -framework CoreFoundation -framework SystemConfiguration` (match upstream's `ldflagsFor` list: upstream also lists `-liconv -lresolv` — check whether static link needs them; include if linker reports missing symbols). macOS dylibs from system frameworks are allowed by existing macOS checks; `pdf_oxide` `.a` itself is statically linked.

### Decision 7: Feature-set and provenance differences accepted explicitly; native version check unchanged

Upstream's prebuilt `.a` compiles additional features (`ocr-ort`, `signatures`, `barcodes`, `tsa-client`, `system-fonts`) and its own Cargo.lock dependency versions. The application code paths (`ExtractTextLines`, `ExtractWords`, `ExtractChars`, `ExtractStructured`, `Annotations`, `Images`, `ExtractPaths`, `RenderPageWithOptions`, `ToMarkdown`) are part of the C ABI and were verified by our probe (`internal/pdf` suite passed). `ocr-ort` loads ONNX Runtime via `libloading` (`dlopen`) only if an OCR function is called; kparsers never calls OCR APIs (`docs/pdf-behavior.md` and `docs/operator-guide.md` already document OCR disabled). `expectedNativeVersion = "0.3.82"` still matches upstream's `pdf_oxide_version()` (`"0.3.82"` verified in probe), so `Initialize()` version guard is unchanged.

## Risks / Trade-offs

- **[Risk] Static glibc link warnings about `dlopen` (`libloading` from `ocr-ort`) and `getaddrinfo` in statically linked executables** → Mitigation: `netgo` and `osusergo` keep Go's DNS and user lookups in pure Go so glibc `getaddrinfo`/NSS is never called; OCR is never invoked so `ort`'s `dlopen` path is unreachable. Validate with CI's full native-tagged `go test ./...` suite, golden report, browser/RSS integration tests, and runtime PDF extraction inside the `scratch` containers. Do not treat the linker warnings alone as test failures, and verify they do not appear on stderr in a way scripts misparse.
- **[Risk] Upstream Cargo.lock dependency drift changes PDF output vs. our previous crates.io + `native-pdf-oxide.Cargo.lock` build** → Mitigation: run native-tagged `go test ./...` and inspect the `pdf-golden-comparison` artifact. Because `pdf_oxide` core version stays `0.3.82` and our probe's full `internal/pdf` suite passed with zero changes, goldens are expected to match; if a golden differs, review the diff explicitly and only update goldens or pipeline revision as a deliberate, documented decision in apply phase (not silently).
- **[Risk] Prebuilt `.a` brings extra features (OCR/ORT, signatures, barcodes, TSA, system fonts) into the binary, increasing binary size and potentially introducing runtime behavior paths** → Mitigation: accept larger static binary (~88 MB measured in probe; still a single self-contained executable on `scratch`), keep static check and Trivy scans, and confirm no OCR code is reachable. `system-fonts` on `scratch` finds no font files under `/usr/share/fonts` — vector figure rendering of embedded PDF fonts already worked in our host test, and vector-region image rendering tests must run in the `scratch` container to verify font rendering behavior without OS fonts. (Note: `internal/pdf` tests with `pdf_oxide_native` pass on the host; CI's container integration test for vector graphics is the authoritative `scratch` check.)
- **[Risk] License compliance for redistributing MIT/Apache-2.0 static code inside `scratch` images and standalone binaries** → Mitigation: upstream tarballs include `LICENSE-MIT`, `LICENSE-APACHE`, and `NOTICE`. The fetch script extracts and preserves them next to the native output. Keep the existing repo license attribution and, where practical (e.g. standalone extractor release archive notes or build metadata), reference upstream license texts without adding runtime files to `scratch` unless needed for compliance (include this check in the license/docs task; static linking Rust crates may carry third-party notices in upstream `sbom.cdx.json`).
- **[Risk] Windows MSYS2 MinGW linker differs from the Ubuntu cross-mingw used in our probe** → Mitigation: `check_mingw_library.py` upstream runs ensures compatibility with GNU ld before 2.44, and CI's `build-extractor-binaries.yml` runs on `windows-latest` MSYS2 and checks the resulting `.exe` with `check-static-binary.sh` and native-tagged CLI tests where applicable. If MSYS2 GNU ld has symbol resolution order issues, wrap archive in `-Wl,--start-group ... -Wl,--end-group` (already planned).
- **[Risk] GitHub Releases download unavailability or rate limiting during Docker/CI builds now that Dockerfiles download from GitHub** → Mitigation: download once per builder stage using BuildKit cache mounts for the downloaded tarball (`--mount=type=cache,target=/tmp/pdf-oxide-download`) plus `curl --retry` so layer cache and BuildKit cache absorb repeat builds; optional `actions/cache` on runners. If GitHub Releases are down, builds fail fast with a clear error rather than silently building a different native version.
- **[Risk] TrueNAS / operators used to Alpine shell or Alpine-provided runtime behavior (`docker exec sh`, `apk`) lose shell in `scratch`** → Mitigation: document `scratch` base and absence of shell in `docs/deployment.md` and `docs/ci-workflows.md`; operators debug via logs and `--healthcheck` from the host/Compose healthcheck.

## Migration Plan

1. Author `scripts/native-pdf-oxide.lock` with v0.3.82 release asset SHA-256s (verify against downloaded archives and upstream `.sha256` files) and add `scripts/fetch-pdf-oxide-native.sh`.
2. Update `Dockerfile.api` and `Dockerfile.extractor` to glibc builder + self-contained verified fetch + static link + `FROM scratch` runtime; remove `PDF_OXIDE_NATIVE_STAGE` from `compose.yaml`.
3. Update `ci.yml`, `publish-containers.yml`, `fuzz-smoke.yml`, and `build-extractor-binaries.yml` to drop Cargo/native build jobs and artifact hand-offs and link prebuilt `.a` on glibc/MinGW/macOS.
4. Delete `scripts/build-pdf-oxide-native.sh` and `scripts/native-pdf-oxide.Cargo.lock`; check `.gitignore`, `.gitleaksignore`, `scripts/check-go.sh`, and docs/scripts for references to removed files and clean them up.
5. Run local verification (fetch script tamper test, glibc static `go test -tags pdf_oxide_native,netgo,osusergo ./...`, `docker build` of both images, `check-static-binary.sh`, container smoke checks on `scratch`), then rely on GitHub Actions PR CI (native tests/goldens, image builds, integration e2e, TrueNAS UID 568 RSS case) and a manual `build-extractor-binaries.yml` dispatch for all 3 OS binaries before archiving.
6. **Rollback**: revert the change commit(s) to restore `build-pdf-oxide-native.sh`, Cargo.lock pins, musl linking, and `alpine:3.25` runtime stages. No database schema or data migration is involved; existing `/data` and `/output` volumes remain compatible because binary paths, UID:GID `568:568`, and env vars are unchanged.

## Open Questions

None blocking. Exact minimal linker flag set on `golang:1.27.5-bookworm` (whether `-lstdc++` is already emitted by `go-hunspell` or must be passed explicitly) is determined during implementation and verified by a clean static link plus `check-static-binary.sh`; it does not alter the design or specs.
