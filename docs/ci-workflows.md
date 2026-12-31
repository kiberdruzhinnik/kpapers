# CI workflows, checks, and caching

GitHub Actions is the validation path for the Go migration. The workflow map is:

| Trigger | Workflow | Main checks |
| --- | --- | --- |
| Pull request to `main` | `ci.yml` | Go module and application checks, native-tagged Go tests against the checksum-pinned prebuilt `pdf_oxide` archive, frontend lint and tests, Docker image builds, static binary checks, and browser/RSS integration suites. |
| Pull request to `main` | `code-quality.yml` | ShellCheck, Ruff for Python E2E scripts, Semgrep, Trivy filesystem scan, and Gitleaks git history secret scan. Go and native PDF test suites run in `ci.yml`. |
| Pull request, weekly schedule, or manual dispatch | `fuzz-smoke.yml` | Bounded Go fuzzing for untrusted inputs and native PDF extraction. PR runs use short smoke windows; scheduled/manual runs retain longer fuzz output. |
| Manual dispatch | `build-extractor-binaries.yml` | Static Linux amd64 and Windows amd64 extractors and the macOS arm64 extractor, uploaded with the established artifact names. |
| Push to `main` or a `v*.*.*` tag | `publish-containers.yml` | Build, scan, and publish the API and web images for `linux/amd64`. |
| Manual dispatch | `publish-containers.yml` | Build, scan, and publish only the extractor image for `linux/amd64`; API and web jobs are skipped. |

## Go and native PDF checks

The supported Go baseline is 1.27.5. `go.mod` and the Docker builders pin that version. `scripts/check-go.sh` checks module freshness, `gofmt`, `go vet`, and Go tests. The native test job uses the `pdf_oxide_native` build tag with the checksum-verified `pdf_oxide` 0.3.82 static library.

The native library comes from upstream's versioned GitHub Release FFI archive. `scripts/native-pdf-oxide.lock` records version `0.3.82`, each supported asset name, and its committed SHA-256. `scripts/fetch-pdf-oxide-native.sh` verifies the archive before extraction, normalizes the library/header paths, and revalidates archive, header, library, metadata, and the required C symbol before reusing local output. CI fetches the Linux archive directly on the glibc runner; fuzz and extractor jobs fetch their platform archive directly. Docker builders fetch and verify their archive inside the image build. No build/test workflow invokes Cargo or Rust, and no native artifact upload/download or shared native-build cache remains.

The browser/RSS integration job fetches the pinned Linux archive and runs the native-tagged Go suite directly on `ubuntu-latest` with the glibc linker. It then builds API and extractor images without a host-staged native directory; their Debian Go builder stages fetch the archive themselves. The quickstart smoke uses the same self-contained Docker build. `publish-containers.yml` preserves image selection and BuildKit cache scopes `api` and `extractor`; those caches now cover ordinary image layers.

The integration job runs the Go suite against the verified native archive and uploads the PDF golden comparison for review. API and extractor Docker builds run the static binary checker in their Go builder stages and finish with `scratch` runtimes; integration checks both binaries and extracts a fixture PDF with the production extractor image. The Go package suite covers SQLite DSN pragmas, migrations, and repository behavior; browser/RSS integration includes the TrueNAS temp-storage case as UID `568:568`. The API uses `/data` for SQLite temp spill files. The main CI workflow owns `scripts/check-go.sh` and native-tagged application tests; `code-quality.yml` runs the separate shell, Python, Semgrep, and Trivy checks without repeating Go suites.

The browser/RSS integration job builds production API, web, and extractor images, checks the API and extractor binaries, and runs `scripts/integration-e2e.sh` against those images. It covers the browser suite, provider and Miniflux behavior, and the TrueNAS RSS temp-storage case. It then runs `tests/e2e/migration_rollback.py` against a copy of the SQLx-migrated SQLite fixture, using the previously published Rust API image `ghcr.io/kiberdruzhinnik/kpapers-api:sha-e5db18f` for rollback. The test checks migration no-op, `pdf-text-v60` refresh reprocessing, last-success retention, and RSS service after rollback. GitHub Actions run 52916617965 passed with eight existing SQLx migration rows unchanged, a Go `pdf-text-v60:pdf_oxide` refresh fingerprint, preservation of successful cache bytes after a later provider failure, and HTTP 200 RSS from the previous Rust image on the same volume. The API and extractor runtime stages use Alpine without installing extra runtime packages; the API sets `/data` as both its SQLite and temporary spill directory.

## Fuzzing and extractor artifacts

`fuzz-smoke.yml` downloads the checksum-pinned Linux static archive and runs `scripts/fuzz-smoke.sh` on `ubuntu-latest` with Go 1.27.5 and glibc. Fuzz targets cover PDF bytes, proxy and URL parsing, authentication cookies, forum inputs, and date parsing. The workflow uploads crash data on failure and keeps longer scheduled/manual output.

Maintainers run `build-extractor-binaries.yml` manually from the Actions page, selecting the branch or tag to build. Pushes and tags do not start this workflow. It downloads the platform-specific `pdf_oxide` static release archive with the committed SHA-256 pin, then links the Go CLI against it. Artifacts remain named `kpapers-extract-linux-amd64`, `kpapers-extract-windows-amd64`, and `kpapers-extract-macos-arm64`; the Windows file keeps its `.exe` suffix. Linux and Windows binaries are checked for non-system shared-library dependencies. macOS output is checked so linked dynamic libraries come from the system locations.

## Container and frontend checks

`Dockerfile.api` and `Dockerfile.extractor` use `golang:1.27.5-bookworm` builders to fetch the pinned glibc-targeted archive and link the Go binaries statically with cgo. Their runtime images use `scratch`, UID:GID `568:568`, and pre-created writable `/data` or `/output` directories. The images contain no shell, package manager, or shared libraries. The API embeds TLS roots with `golang.org/x/crypto/x509roots/fallback` rather than installing a CA package.

The frontend job uses Node.js 22, `npm ci`, lint, and unit tests. The web image build remains independent of the API and is published with the existing `linux/amd64` layout.

The extractor container is published manually from the Actions page by running `Publish containers` with the desired branch or version tag selected. That dispatch runs only the `kpapers-extractor` matrix entry; ordinary main and version-tag pushes publish API/web without building or publishing the extractor container. The separately downloadable Linux, Windows, and macOS binaries remain available through `build-extractor-binaries.yml`.

## Reproducing checks

Run the Go unit and freshness checks with:

```sh
./scripts/check-go.sh
```

The native tests and Docker integration require the checksum-verified native archive. Fetch it locally with `PDF_OXIDE_PLATFORM=linux-amd64 PDF_OXIDE_OUTPUT_DIR=.tmp/pdf-oxide-native ./scripts/fetch-pdf-oxide-native.sh`; the script validates the committed pin and every reused archive. For integration suites using images built separately, set `E2E_SKIP_APP_BUILD=true` only after building/tagging the matching images.

The pull request run is the source of evidence for static linking, native PDF behavior, Docker permissions, HTTPS roots, and end-to-end migration contracts. Do not treat a Go-only package run as evidence for those container and cgo checks.
