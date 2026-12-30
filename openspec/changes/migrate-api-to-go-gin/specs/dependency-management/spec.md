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
GitHub Actions SHALL cache the built `pdf_oxide` static library using a key that identifies the build target, native compiler toolchain, crate metadata, committed native Cargo lockfile, and build script. A cache hit SHALL be validated against the current crates.io archive checksum, header, lockfile, build metadata, native archive digest, and required C symbol before use. CI SHALL continue publishing the native library artifact for downstream jobs on both cache hits and misses.

#### Scenario: Rebuild after a native input changes
- **WHEN** the target, native toolchain, crate metadata, committed native lockfile, or build script changes
- **THEN** CI uses a new cache key and builds the native library from the checksum-verified crates.io source

#### Scenario: Reuse the native library on a rerun
- **WHEN** CI reruns with the same native inputs and a matching cache entry
- **THEN** it validates and reuses the cached static library without recompiling it, then uploads it for downstream cgo jobs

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
