# Test coverage map

This map ties production behavior and trust boundaries to the Go tests and GitHub Actions suites that exercise them.

## Go backend coverage

| Area | Coverage |
| --- | --- |
| Configuration, domain, proxy, and authentication | Package tests cover defaults, environment parsing, URL normalization, percent decoding, proxy precedence and redaction, Argon2 PHC compatibility, session-cookie validation, and exact cookie attributes. |
| SQLite, migrations, and repositories | Package tests cover DSN translation, pragmas, migration checksums, timestamps, repository queries, foreign-key constraints, and Rust-migrated database fixtures. Browser/RSS integration checks the SQLite temp-storage failure case as UID 568. |
| Providers and background services | Tests cover HTTP proxy isolation, redirect and host policies, SSRF validation, size limits, provider parsing, RSS refresh behavior, scheduler stop behavior, extraction failure retention, and fixture-backed forum parsing. The download regression test confirms CDN redirects reach the per-hop validator before a new target is contacted. |
| PDF extraction and rendering | `internal/pdf` tests cover the `pdfoxide` bridge, line/word/character reconstruction, Go-side source glyph and source-proven spacing recovery, complete numeric and URL tokens, ambiguous recovery rejection, same-PDF Markdown URL fallback matched to positioned fragments, Sponsr date/time body preservation, uppercase ampersand initialism normalization across text, first-page text, HTML, and Markdown, Skladchik purchase-block and artwork cleanup, layout, links, Hunspell hyphenation, image budgets and resizing, vector cropping, safe HTML/Markdown, site cleanup, and cache revision 63. Native-tagged tests process fixture PDFs and malformed inputs with the checksum-pinned prebuilt `pdf_oxide` static archive on glibc. |
| RSS and exports | `internal/rss`, `internal/services`, and `internal/export` tests cover XML dates and escaping, public download redirects, deterministic ZIP paths, entry names, contents, and timestamps. |
| Gin API | `httptest` tests cover engine registration, wildcard routes, public and authenticated route groups, request limits, status/body contracts, JSON escaping, cookies, path-only request logs, and recovery behavior. Browser and RSS integration suites exercise the deployed API. |
| Extractor CLI | CLI tests cover local and provider source classification, validated provider redirects, proxy validation, exact-file and directory output, safe deterministic filenames, exit summaries, atomic replacement, and native PDF extraction. |

## GitHub Actions checks

| Check | Workflow | Evidence |
| --- | --- | --- |
| `scripts/check-go.sh` | `ci.yml` | Module freshness, formatting, vet, and Go tests on Go 1.27.5. |
| Native PDF and container integration | `ci.yml` | Native-tagged Go tests use the verified glibc-targeted release archive; production API, web, and extractor images build; static binaries, `scratch` runtime behavior, fixture extraction, HTTPS roots, browser tests, provider/Miniflux checks, and TrueNAS temp-storage behavior are checked. |
| Fuzz smoke | `fuzz-smoke.yml` | Go fuzzing exercises parser, URL, cookie, date, and PDF inputs with bounded runtime and retained failure artifacts. |
| Shell, Python, Semgrep, and Trivy | `code-quality.yml` | Maintained scripts and `tests/e2e` tooling are linted; Semgrep and filesystem Trivy reports are uploaded. |
| Cross-platform CLI binaries | `build-extractor-binaries.yml` | Manual dispatch builds Linux amd64, Windows amd64, and macOS arm64 artifacts against the matching native engine. |
| Container publication | `publish-containers.yml` | Image scan and `linux/amd64` publish rules remain in place. |

The OpenSpec migration is not complete until GitHub Actions validates each native, container, integration, and migration behavior. Static checks do not replace the PDF fixture/golden comparison or the database upgrade and rollback evidence.

## Local commands

For Go package checks, run:

```sh
./scripts/check-go.sh
```

Fetch the matching checksum-verified `pdf_oxide` static library on a glibc host before native tests:

```sh
PDF_OXIDE_PLATFORM=linux-amd64 \
PDF_OXIDE_OUTPUT_DIR=.tmp/pdf-oxide-native \
./scripts/fetch-pdf-oxide-native.sh
native_dir="$PWD/.tmp/pdf-oxide-native"
CGO_ENABLED=1 \
CGO_CFLAGS="-I$native_dir/include" \
CGO_LDFLAGS="-Wl,--start-group $native_dir/lib/libpdf_oxide.a -lm -lpthread -ldl -lrt -lutil -lstdc++ -Wl,--end-group" \
CGO_LDFLAGS_ALLOW='-Wl,.*' \
go test -tags pdf_oxide_native,netgo,osusergo ./...
```

The API and extractor Dockerfiles download and verify their own archive in a `golang:1.27.5-bookworm` builder, link statically, and use `scratch` runtimes with no shell or shared libraries. For individual integration suites, `./scripts/ui-e2e.sh` and `bash ./scripts/e2e.sh` isolate the browser and provider/Miniflux checks; `./scripts/integration-e2e.sh` is the combined entry point.
