# Spec Delta

## ADDED Requirements

### Requirement: Compile with current compatible Go modules
Before compiling the Go backend, committed `go.mod` and `go.sum` SHALL resolve Go modules to the newest versions compatible with manifest constraints and the supported Go toolchain. Builds SHALL use the project's supported Go baseline version, pinned consistently between `go.mod` and container build stages.

#### Scenario: A compatible Go module update is available before compilation
- **WHEN** the project is prepared for compilation and a Go module dependency has a newer version available that satisfies manifest constraints and the supported Go toolchain
- **THEN** `go.mod` and `go.sum` are updated to that version before compilation

#### Scenario: No compatible Go module update is available
- **WHEN** the project is prepared for compilation and a Go module dependency has no newer version compatible with manifest constraints and the supported Go toolchain
- **THEN** the newest compatible version remains locked in `go.mod` and `go.sum`

#### Scenario: Build container uses the supported Go toolchain
- **WHEN** a maintainer builds the API or extractor binaries in CI or with the published Dockerfiles
- **THEN** the build runs with the Go baseline version declared for the project rather than an unpinned or older Go toolchain

### Requirement: Pin the native PDF engine from crates.io
The cgo PDF binding and native `pdf_oxide` engine SHALL use the matching 0.3.82 release for this migration. Native source SHALL be downloaded from the versioned crates.io crate archive, checked against a committed SHA-256 value, and built with a committed native Cargo lockfile using `--locked` after that lockfile is resolved.

#### Scenario: Build the native PDF engine
- **WHEN** CI or a Docker builder produces the native library for the Go binding
- **THEN** it builds unmodified `pdf_oxide` 0.3.82 from its crates.io archive, verifies the archive checksum before extraction, and uses the committed native dependency lockfile

#### Scenario: Upgrade the PDF engine and binding together
- **WHEN** a later `pdf_oxide` release is selected for the application
- **THEN** the Go binding module and native crate are upgraded to the matching release together, and the archive checksum, native lockfile, static-link spike, and extraction compatibility checks are refreshed as one change

### Requirement: Reuse the verified native PDF library in CI
CI SHALL cache the complete verified native output using keys for runner OS, target, toolchain, crate metadata, lockfile, and build script. Compatible jobs SHALL share keys and paths, while distinct targets SHALL use separate keys. Cache hits SHALL validate metadata, archive, header, digest, lockfile, and C symbol and report reuse. Native build jobs SHALL upload the output on hits and misses. Go fuzz and browser/RSS jobs SHALL download and use it without rebuilding.

#### Scenario: Rebuild after a native input changes
- **WHEN** the target, native toolchain, crate metadata, committed native lockfile, or build script changes
- **THEN** CI uses a new cache key and builds the native library from the checksum-verified crates.io source

#### Scenario: Reuse the native library on a rerun
- **WHEN** any direct-build workflow reruns with the same native inputs and a matching cache entry
- **THEN** it validates and reuses the cached static library without recompiling it, then uploads it for downstream cgo jobs

#### Scenario: Share a compatible cache across workflows
- **WHEN** the CI, fuzz, or Linux extractor workflow builds the same Linux target with the same native toolchain and inputs
- **THEN** each workflow addresses the same complete verified cache entry and reports reuse on a cache hit

#### Scenario: Cache every native extractor target
- **WHEN** the extractor matrix builds Linux, Windows, or macOS native libraries
- **THEN** each target uses its own compiler-and-target-specific cache, saves a valid output after a miss, and reuses it on a later run

#### Scenario: Use the prebuilt library in downstream CI jobs
- **WHEN** the Go parser/native PDF fuzz job or browser/RSS integration job needs the Linux static library
- **THEN** it downloads the artifact produced by the verified native build job and links/builds against that artifact without invoking Cargo again
- **AND** Docker integration builds select the prebuilt native stage from the downloaded artifact

#### Scenario: Exercise quickstart in the integration job
- **WHEN** CI runs the quickstart smoke after downloading the native artifact
- **THEN** the Compose API build selects the prebuilt native stage and uses the downloaded artifact without rebuilding `pdf_oxide`

### Requirement: Reuse native Docker builder layers
CI and publish workflows SHALL use identical persistent BuildKit GitHub Actions cache scopes for API and extractor native-builder layers.

#### Scenario: Reuse native Docker builder layers
- **WHEN** CI or the publish workflow builds API or extractor images with BuildKit
- **THEN** both workflows use the same persistent GitHub Actions cache scope for that image so the native static-library builder layer can be reused

### Requirement: Avoid duplicate application checks in pull-request workflows
The primary CI workflow SHALL own Go module, formatting, vet, unit, and native-tagged test suites. The code-quality workflow SHALL retain checks with distinct coverage without repeating these suites.

#### Scenario: Run CI and code-quality for one pull request
- **WHEN** both workflows validate the same pull request commit
- **THEN** Go application suites run once in CI while ShellCheck, Ruff, Semgrep, and Trivy remain in code-quality

### Requirement: Keep SQLite compatibility checks in maintained suites
SQLite compatibility SHALL be covered by the regular Go package and application integration suites. Once the one-off SQLite behavior spike is recorded, CI SHALL NOT keep a separate Alpine temp-and-lock probe job.

#### Scenario: Validate SQLite behavior in pull-request CI
- **WHEN** GitHub Actions validates a pull request
- **THEN** the Go suite checks SQLite DSN pragmas, migrations, and repository behavior
- **AND** browser/RSS integration checks the configured temp-storage failure case as UID `568:568`
- **AND** CI has no standalone modernc SQLite Alpine temp-and-lock probe job

### Requirement: Restrict Cargo to native PDF builds
Cargo SHALL NOT build, test, lint, or resolve dependencies for the Go application or extractor. Active Cargo commands in scripts, CI, and Docker builds SHALL be limited to compiling the unmodified crates.io `pdf_oxide` source into the native static library required by the Go cgo binding, using its committed native lockfile.

#### Scenario: Build and verify the Go application
- **WHEN** CI or a maintainer builds or checks the API and extractor
- **THEN** Go commands build and verify application code without an application Cargo manifest or application Cargo commands

#### Scenario: Build the native PDF library
- **WHEN** CI or a Docker builder needs the cgo native library
- **THEN** Cargo runs only through the dedicated native build script and its callers, using the checksum-verified crates.io source and committed native lockfile

## REMOVED Requirements

### Requirement: Compile with current compatible Cargo packages
**Reason**: The Rust backend and Cargo manifests are replaced by a Go module; Cargo dependency resolution and `Cargo.lock` no longer govern backend compilation.
**Migration**: Maintain `go.mod` and `go.sum` under the Go module freshness and toolchain rules above; remove the application `Cargo.toml`, application `Cargo.lock`, `.cargo/`, and `scripts/check-cargo-freshness.sh` from application CI. Retain `scripts/native-pdf-oxide.Cargo.lock` and the Cargo build needed only for the native `pdf_oxide` cgo library.
