# CI workflows, checks, and caching

GitHub Actions is the validation path for the Go migration. The workflow map is:

| Trigger | Workflow | Main checks |
| --- | --- | --- |
| Pull request to `main` | `ci.yml` | Go module and application checks, checksum-verified native `pdf_oxide` build, native-tagged Go tests, frontend lint and tests, Docker image builds, static binary checks, and browser/RSS integration suites. |
| Pull request to `main` | `code-quality.yml` | ShellCheck, Ruff for Python E2E scripts, Semgrep, Trivy filesystem scan, and Gitleaks git history secret scan. Go and native PDF test suites run in `ci.yml`. |
| Pull request, weekly schedule, or manual dispatch | `fuzz-smoke.yml` | Bounded Go fuzzing for untrusted inputs and native PDF extraction. PR runs use short smoke windows; scheduled/manual runs retain longer fuzz output. |
| Manual dispatch | `build-extractor-binaries.yml` | Static Linux amd64 and Windows amd64 extractors and the macOS arm64 extractor, uploaded with the established artifact names. |
| Push to `main` or a `v*.*.*` tag | `publish-containers.yml` | Build, scan, and publish the API and web images for `linux/amd64`. |
| Manual dispatch | `publish-containers.yml` | Build, scan, and publish only the extractor image for `linux/amd64`; API and web jobs are skipped. |

## Go and native PDF checks

The supported Go baseline is 1.27.5. `go.mod` and the Docker builders pin that version. `scripts/check-go.sh` checks module freshness, `gofmt`, `go vet`, and Go tests. The native test job uses the `pdf_oxide_native` build tag with the checksum-verified `pdf_oxide` 0.3.82 static library.

The native library is built from the unmodified crates.io archive. `scripts/native-pdf-oxide.lock` records the release and archive checksum; `scripts/native-pdf-oxide.Cargo.lock` fixes the native crate's dependencies. Direct-build workflows verify the archive on every run. CI, fuzz, and the Linux extractor matrix use the same runner-temp output path and exact Linux cache key, so matching target/toolchain builds share the verified static library. Windows and macOS extractor jobs use separate cache entries keyed by target and their native compiler/toolchain identities. Every cache hit checks the header, lockfile, build metadata, archive digest, and required C symbol, and the workflow fails if a cache hit is not reported as reused. A cache miss saves the complete verified output for a later run.

The CI `native-pdf-oxide` job uploads its verified output as `pdf-oxide-linux-musl`; the browser/RSS integration job downloads it and runs the native-tagged Go suite. Integration passes `PDF_OXIDE_NATIVE_STAGE=prebuilt-native` to the API and extractor Dockerfiles, so those Docker builds do not run Cargo. The quickstart smoke passes the same stage through Compose's API build argument and reuses the downloaded artifact. The separate `fuzz-smoke.yml` workflow builds or reuses the same keyed native output in its own artifact job, uploads it, and has the Go parser/native PDF fuzz job download it before running. API and extractor Docker builds retain BuildKit scopes `api` and `extractor` in both CI and publish workflows for other native-builder layers and reruns.

The integration job runs the Go suite against the verified native archive and uploads the PDF golden comparison for review. The API and extractor Docker builds run the static binary checker in their Go builder stages; integration checks both resulting binaries and extracts a fixture PDF with the production extractor image. The Go package suite covers SQLite DSN pragmas, migrations, and repository behavior; browser/RSS integration includes the TrueNAS temp-storage failure case as UID `568:568`. The one-off Alpine SQLite probe was removed after its results were recorded in the migration design. The main CI workflow owns `scripts/check-go.sh` and native-tagged application tests; `code-quality.yml` runs the separate shell, Python, Semgrep, and Trivy checks without repeating Go suites.

The browser/RSS integration job builds production API, web, and extractor images, checks the API and extractor binaries, and runs `scripts/integration-e2e.sh` against those images. It covers the browser suite, provider and Miniflux behavior, and the TrueNAS RSS temp-storage case. It then runs `tests/e2e/migration_rollback.py` against a copy of the SQLx-migrated SQLite fixture, using the previously published Rust API image `ghcr.io/kiberdruzhinnik/kpapers-api:sha-e5db18f` for rollback. The test checks migration no-op, `pdf-text-v60` refresh reprocessing, last-success retention, and RSS service after rollback. GitHub Actions run 52916617965 passed with eight existing SQLx migration rows unchanged, a Go `pdf-text-v60:pdf_oxide` refresh fingerprint, preservation of successful cache bytes after a later provider failure, and HTTP 200 RSS from the previous Rust image on the same volume. The API and extractor runtime stages use Alpine without installing extra runtime packages; the API sets `/data` as both its SQLite and temporary spill directory.

## Fuzzing and extractor artifacts

`fuzz-smoke.yml` builds the same native PDF library and runs `scripts/fuzz-smoke.sh` in the pinned Alpine Go image. Fuzz targets cover PDF bytes, proxy and URL parsing, authentication cookies, forum inputs, and date parsing. The workflow uploads crash data on failure and keeps longer scheduled/manual output.

Maintainers run `build-extractor-binaries.yml` manually from the Actions page, selecting the branch or tag to build. Pushes and tags do not start this workflow. It builds the platform-specific native `pdf_oxide` archive from the committed crate lock, then links the Go CLI against it. Artifacts remain named `kpapers-extract-linux-amd64`, `kpapers-extract-windows-amd64`, and `kpapers-extract-macos-arm64`; the Windows file keeps its `.exe` suffix. Linux and Windows binaries are checked for non-system shared-library dependencies. macOS output is checked so linked dynamic libraries come from the system locations.

## Container and frontend checks

`Dockerfile.api` and `Dockerfile.extractor` build `pdf_oxide` as a musl static library, then build Go with cgo and external static linking. Runtime images use Alpine, UID:GID `568:568`, and writable `/data` or `/output` directories. The API embeds TLS roots with `golang.org/x/crypto/x509roots/fallback` rather than installing a CA package.

The frontend job uses Node.js 22, `npm ci`, lint, and unit tests. The web image build remains independent of the API and is published with the existing `linux/amd64` layout.

The extractor container is published manually from the Actions page by running `Publish containers` with the desired branch or version tag selected. That dispatch runs only the `kpapers-extractor` matrix entry; ordinary main and version-tag pushes publish API/web without building or publishing the extractor container. The separately downloadable Linux, Windows, and macOS binaries remain available through `build-extractor-binaries.yml`.

## Reproducing checks

Run the Go unit and freshness checks with:

```sh
./scripts/check-go.sh
```

The native tests and Docker integration require the checksum-verified native archive. CI provides it as an artifact and validates every reuse against the current lock and source checksum. For integration suites using images built separately, set `E2E_SKIP_APP_BUILD=true` only after building/tagging the matching images.

The pull request run is the source of evidence for static linking, native PDF behavior, Docker permissions, HTTPS roots, and end-to-end migration contracts. Do not treat a Go-only package run as evidence for those container and cgo checks.
