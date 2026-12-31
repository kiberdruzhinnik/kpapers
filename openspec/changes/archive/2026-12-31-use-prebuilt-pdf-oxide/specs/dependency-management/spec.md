# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Pin the prebuilt native PDF engine
The cgo PDF binding and native `pdf_oxide` engine SHALL use matching 0.3.82 releases. Native static libraries SHALL be downloaded from upstream's versioned GitHub Release FFI archives and verified against committed per-platform SHA-256 hashes before use.

#### Scenario: Download and verify the prebuilt native PDF engine
- **WHEN** CI, a Docker builder, or a maintainer prepares the native library for a target platform
- **THEN** it downloads the matching upstream `pdf_oxide` GitHub Release static FFI archive and verifies the committed SHA-256 value before extracting the archive

#### Scenario: Reject a native archive checksum mismatch
- **WHEN** a downloaded or cached prebuilt native archive does not match its committed SHA-256 value
- **THEN** verification fails and the archive is not used to link the application or extractor

#### Scenario: Upgrade the PDF engine and binding together
- **WHEN** a later `pdf_oxide` release is selected for the application
- **THEN** the Go binding module and upstream native release version are upgraded to the matching release together, and the committed archive SHA-256 pins, static-link checks, and extraction compatibility checks are refreshed as one change

### Requirement: Build without Cargo or a Rust toolchain
Scripts, CI workflows, and Dockerfiles SHALL NOT invoke Cargo to build the API, the standalone extractor, or the native PDF static library. Building the application SHALL require only Go and, for cgo linking, the platform C/C++ linker plus the verified prebuilt static library and header.

#### Scenario: Docker builds run without Cargo
- **WHEN** CI or a maintainer builds the API or extractor image
- **THEN** all builder stages run without Cargo commands or a Rust toolchain stage and link against the verified prebuilt static library

#### Scenario: CI workflows do not invoke Cargo
- **WHEN** CI, publish, fuzz, or standalone extractor workflows prepare and build native-linked Go binaries
- **THEN** no active workflow step or build script invokes Cargo

## REMOVED Requirements

### Requirement: Pin the native PDF engine from crates.io
**Reason**: Upstream publishes prebuilt `pdf_oxide` static FFI archives for all supported targets, so compiling the native library from crates.io source with Cargo and a committed native Cargo lockfile is unnecessary.
**Migration**: Use upstream GitHub Release `pdf_oxide-go-ffi-*` static archives pinned by version and committed per-platform SHA-256 hashes as specified by `Pin the prebuilt native PDF engine`. Remove `scripts/native-pdf-oxide.Cargo.lock` and the Cargo build path.

### Requirement: Reuse native Docker builder layers
**Reason**: Dockerfiles no longer have a native Rust static-library builder stage, so BuildKit cache sharing dedicated to compiled native-builder layers has no object to cache.
**Migration**: Dockerfiles fetch and verify the prebuilt native archive in the Go builder stage. Keep ordinary image BuildKit caching if useful, without requiring shared native-builder cache scopes.

### Requirement: Restrict Cargo to native PDF builds
**Reason**: Native `pdf_oxide` static libraries are now downloaded prebuilt, so Cargo has no remaining role in building either the application or the native PDF engine.
**Migration**: Remove the dedicated native Cargo build script and workflow steps, and enforce the no-Cargo build contract in `Build without Cargo or a Rust toolchain`.
