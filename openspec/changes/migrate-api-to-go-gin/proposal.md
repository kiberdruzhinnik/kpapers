# Proposal

## Why

We want to move the kpapers backend from Rust (axum, tokio, sqlx) to Go (Gin and Go libraries) for our team's preferred toolchain and simpler application development, while keeping external behavior, existing SQLite databases, and API contracts compatible with near-zero regressions. `pdf_oxide` 0.3.81 is now consumed unmodified from crates.io (`pdf-text-v59` pipeline), which makes its official Go `pdfoxide` bindings usable at the same engine version as the application.

## What Changes

- Replace the Rust backend (`src/**/*.rs`, `Cargo.toml`, `Cargo.lock`, Cargo workspace/fuzz crate) with a Go 1.27.5 module (latest stable Go at proposal time) built with `CGO_ENABLED=1`.
- Replace the HTTP server with **Gin** (`github.com/gin-gonic/gin`), preserving routes, HTTP methods, status codes, JSON bodies (no HTML escaping, `application/json` content type without charset, null-vs-omitted semantics), session cookie attributes, RSS XML bytes, ZIP entries, and 307 download redirects (empty body + `Location`).
- Use stock `github.com/yfedoseev/pdf_oxide/go` (`pdfoxide`) **cgo bindings only** for PDF extraction (no custom Rust FFI crate, no `pdf_oxide` source patches), linking against an **unmodified `pdf_oxide` 0.3.81 musl staticlib** compiled in the Docker builder so shipped Go binaries remain fully static (`readelf` shows no `NEEDED` shared objects). Port the ~3,000 lines of project-owned PDF post-processing (`src/pdf/*` layout, links/decimal repair, image budgets/banner filter, HTML/Markdown rendering, site cleanup) to Go. **BREAKING (reviewed internal output drift):** where stock `pdfoxide` types omit fields (`line.words`, per-char italic/weight flags, `catalog()`/`resolve_object()`), apply pure-Go workarounds and accept reviewed golden updates; use `RenderPageWithOptions` with `WithAnnotationsOff()` + Go crop for vector figures, rendered-pixel color sampling for orange quote rules, and an `ExtractStructured` font-style map for italic/weight hints. Bump `EXTRACTION_PIPELINE_REVISION` from 59 to 60 so cached content reprocesses once.
- Move the runtime container base from `FROM scratch` to **Alpine** (`alpine:3.x`) while keeping binaries statically linked (no `DT_NEEDED` libraries), keeping `USER 568:568` and `/data` volume semantics, and embedding Mozilla TLS roots via `golang.org/x/crypto/x509roots/fallback` (`x509.SetFallbackRoots`) instead of installing an OS `ca-certificates` package. **BREAKING (image base contents):** the image is now based on Alpine rather than `FROM scratch` (Alpine's `/tmp` exists, affecting the TrueNAS negative temp-dir test).
- Use pure-Go equivalents for non-PDF libraries:
  - Hunspell: `github.com/documatrix/go-hunspell` (`go:embed` of `ru_RU.aff`/`ru_RU.dic`, `OpenBytes` + `Spell`), replacing `spellbook` (verified 0 mismatches on 1,522,461 test queries).
  - SQLite: `modernc.org/sqlite` via `database/sql` (or `jmoiron/sqlx`) replacing `sqlx`, with explicit `_pragma=busy_timeout(5000)` and `_pragma=foreign_keys(1)`, and a custom migration runner compatible with existing `_sqlx_migrations` rows and SHA-384 checksums. **BREAKING (internal build only):** database schema and migration files stay unchanged.
  - Image post-processing: stdlib `image`/`image/png`/`image/jpeg` plus `golang.org/x/image/draw` (`CatmullRom` resize to max 1200px wide) instead of `libcaesium`/mozjpeg and `zune-jpeg` — emits baseline JPEG at quality 80 without progressive/mozjpeg optimization. **BREAKING (inline image bytes/sizes):** inline JPEG bytes change (typically larger) and image-bearing goldens are updated after review.
  - Auth/encoding/time/zip: `golang.org/x/crypto/argon2` (PHC parameter parser), stdlib `crypto/hmac`, `crypto/sha256`, `encoding/base64` (`RawURLEncoding`), `crypto/rand`/`google/uuid`, `time`, `archive/zip`. Argon2 PHC hashes, HMAC session cookies, and SHA-256 content fingerprints remain byte-compatible.
  - HTTP client & URLs: `net/http` with custom `DialContext` for SSRF IP validation + pinning, `DisableCompression: true`, per-hop timeouts and exact redirect policies; custom URL normalization and `NON_ALPHANUMERIC` percent-encoding helpers to match `url::Url`/`percent-encoding` cases.
  - Logging/CLI flags: custom `slog` handler emitting the existing JSON shape with nested `fields` to stdout, preserving `--healthcheck` and `--hash-password` flags and exit/stderr/stdout behavior (`api-logging` spec unchanged).
- Replace Cargo CI scripts/workflows (`scripts/check-rust.sh`, `scripts/check-static-binary.sh` Rust source guard, `fuzz/` Cargo targets) with Go equivalents (`go build`/`go test`, `go vet`, `gofmt`, static-binary ELF check, `go test -fuzz`), and rewrite the `dependency-management` spec from Cargo lockfile freshness to Go module lockfile/toolchain rules. Update TrueNAS temp-storage negative test and migration tests for Alpine and the new migrator; keep Python/Playwright black-box e2e suites as acceptance gates. **BREAKING (development workflow):** local API development uses Go (`go build`/`go test`), not Cargo.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dependency-management`: Replace the Cargo `Cargo.lock` freshness requirement with Go module (`go.mod`/`go.sum`) freshness and pinned Go toolchain requirements.
- `pdf-ingestion`: Update the engine extraction requirement that names Rust `pdf_oxide` and `PdfDocument::extract_text_lines` so it describes `pdfoxide` binding text-line/layout extraction and the `pdfoxide` page order without changing the pdf_oxide engine identity.
- `container-deployment`: Allow an Alpine base runtime image without `apk` package installations and without OS `ca-certificates`/`poppler-utils` packages (keeping embedded TLS roots). Existing static-binary and writable-SQLite-temp requirements stay unchanged.

## Impact

- **Affected code:** All backend code under `src/` and `tests/` (Rust unit/integration tests ported to Go `*_test.go`, golden baselines regenerated/reviewed), `src/bin/kpapers-extract.rs` ported to `cmd/kpapers-extract`, `scripts/` and `.github/workflows/` build/test/static-binary/fuzz gates, `Dockerfile.api`, `Dockerfile.extractor`, and compose/e2e Dockerfiles referencing them. Frontend in `web/` is unchanged and its Playwright tests run against the Go API.
- **Preserved external contracts:** REST API routes/statuses/JSON bodies/headers, session cookie signing/format, Argon2 PHC password hashes, existing SQLite database schema/data and `_sqlx_migrations` compatibility, `DATABASE_URL` (`sqlite:///...`) and environment variable names, `/data` volume, UID:GID `568:568`, RSS XML structure and download redirects, static binaries with no required shared objects, and GHCR image publishing layout (`linux/amd64` API/web/extractor).
- **Dependencies and build chain:** `go.mod`/`go.sum` pin Go libraries; `pdfoxide` cgo uses `pdf_oxide` 0.3.81 musl staticlib (requires `rust` toolchain with musl target + `musl-gcc` only in the builder stage to produce the upstream C staticlib from crates.io `pdf_oxide` 0.3.81 — no Rust application code remains). `pdf_oxide` C FFI panics are guarded inside `ffi_guard` (panic containment across C ABI is preserved). Pure-Go dependencies include `go-hunspell` (v0.1.x, maturity mitigated by differential test + hyphen goldens) and `modernc.org/sqlite`.
