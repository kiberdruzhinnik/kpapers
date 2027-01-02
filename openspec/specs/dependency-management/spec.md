# dependency-management Specification

## Purpose

Keeps Go and native PDF engine dependencies pinned, checksum-verified, and reproducible so project compilations use consistent package resolutions without local native compilation.

## Requirements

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

### Requirement: Pin the prebuilt native PDF engine
The cgo PDF binding and native `pdf_oxide` engine SHALL use matching 0.3.83 releases. Native static libraries SHALL be downloaded from upstream's versioned GitHub Release FFI archives and verified against committed per-platform SHA-256 hashes before use.

#### Scenario: Download and verify the prebuilt native PDF engine
- **WHEN** CI, a Docker builder, or a maintainer prepares the native library for a target platform
- **THEN** it downloads the matching upstream `pdf_oxide` GitHub Release static FFI archive and verifies the committed SHA-256 value before extracting the archive

#### Scenario: Reject a native archive checksum mismatch
- **WHEN** a downloaded or cached prebuilt native archive does not match its committed SHA-256 value
- **THEN** verification fails and the archive is not used to link the application or extractor

#### Scenario: Upgrade the PDF engine and binding together
- **WHEN** a later `pdf_oxide` release is selected for the application
- **THEN** the Go binding module and upstream native release version are upgraded to the matching release together, and the committed archive SHA-256 pins, static-link checks, and extraction compatibility checks are refreshed as one change

### Requirement: Reuse the verified native PDF library in CI
CI SHALL obtain or restore the prebuilt native `pdf_oxide` static library per target and verify it against the committed SHA-256 before linking. Compatible jobs MAY share cache entries for the same target and pin version, while distinct targets use separate cache entries. Downstream Go native-test and fuzz jobs SHALL link a verified static library without invoking Cargo.

#### Scenario: Rebuild after a native input changes
- **WHEN** the prebuilt `pdf_oxide` version or a committed archive SHA-256 changes
- **THEN** CI downloads the matching upstream GitHub Release static library archive and verifies its checksum before linking

#### Scenario: Reuse the native library on a rerun
- **WHEN** a CI cache entry already contains the prebuilt archive matching the committed pin and target on a workflow rerun
- **THEN** CI verifies the cached archive checksum and reuses it without invoking Cargo

#### Scenario: Share a compatible cache across workflows
- **WHEN** the CI, fuzz, or Linux extractor workflow fetches the same Linux prebuilt static library pin and target
- **THEN** each workflow may address a cache entry keyed by the shared native pin and platform asset name and verifies the checksum before linking

#### Scenario: Cache every native extractor target
- **WHEN** the extractor matrix fetches prebuilt native libraries for Linux, Windows, or macOS
- **THEN** each target uses its own cache entry keyed by target and native pin, verifies its archive checksum on hit or download, and never links another target's archive

#### Scenario: Use the prebuilt library in downstream CI jobs
- **WHEN** the Go parser/native PDF fuzz job or browser/RSS integration job needs the Linux static library
- **THEN** it downloads or restores and checksum-verifies the prebuilt Linux static library and links/builds against it without invoking Cargo
- **AND** Docker integration builds obtain and verify the prebuilt static library inside their Dockerfile builder stage without requiring a host-staged native artifact

#### Scenario: Exercise quickstart in the integration job
- **WHEN** CI runs the quickstart smoke after preparing the native static library
- **THEN** the Compose API build produces a statically linked API binary with `pdf_oxide` without selecting a Cargo-based native builder stage or invoking Cargo

### Requirement: Avoid duplicate application checks in pull-request workflows
The primary CI workflow SHALL own Go module, formatting, vet, unit, and native-tagged test suites. The code-quality workflow SHALL retain checks with distinct coverage without repeating these suites.

#### Scenario: Run CI and code-quality for one pull request
- **WHEN** both workflows validate the same pull request commit
- **THEN** Go application suites run once in CI while ShellCheck, Ruff, Semgrep, and Trivy remain in code-quality

### Requirement: Keep SQLite compatibility checks in maintained suites
SQLite compatibility SHALL be covered by the regular Go package and application integration suites. With the one-off SQLite behavior probe recorded, CI SHALL NOT keep a separate Alpine temp-and-lock probe job.

#### Scenario: Validate SQLite behavior in pull-request CI
- **WHEN** GitHub Actions validates a pull request
- **THEN** the Go suite checks SQLite DSN pragmas, migrations, and repository behavior
- **AND** browser/RSS integration checks the configured temp-storage failure case as UID `568:568`
- **AND** CI has no standalone modernc SQLite Alpine temp-and-lock probe job

### Requirement: Build without Cargo or a Rust toolchain
Scripts, CI workflows, and Dockerfiles SHALL NOT invoke Cargo to build the API, the standalone extractor, or the native PDF static library. Building the application SHALL require only Go and, for cgo linking, the platform C/C++ linker plus the verified prebuilt static library and header.

#### Scenario: Docker builds run without Cargo
- **WHEN** CI or a maintainer builds the API or extractor image
- **THEN** all builder stages run without Cargo commands or a Rust toolchain stage and link against the verified prebuilt static library

#### Scenario: CI workflows do not invoke Cargo
- **WHEN** CI, publish, fuzz, or standalone extractor workflows prepare and build native-linked Go binaries
- **THEN** no active workflow step or build script invokes Cargo
