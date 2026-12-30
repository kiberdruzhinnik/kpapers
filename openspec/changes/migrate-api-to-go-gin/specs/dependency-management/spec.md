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

## REMOVED Requirements

### Requirement: Compile with current compatible Cargo packages
**Reason**: The Rust backend and Cargo manifests are replaced by a Go module; Cargo dependency resolution and `Cargo.lock` no longer govern backend compilation.
**Migration**: Maintain `go.mod` and `go.sum` under the Go module freshness and toolchain rules above; remove `Cargo.toml`, `Cargo.lock`, and `scripts/check-cargo-freshness.sh` from CI.
