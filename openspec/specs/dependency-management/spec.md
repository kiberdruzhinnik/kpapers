# dependency-management Specification

## Purpose

Keeps Cargo dependency versions current and recorded so project compilations use reproducible, up-to-date package resolutions.

## Requirements

### Requirement: Compile with current compatible Cargo packages

Before compiling the project, the dependency lockfile SHALL resolve every Cargo package to the newest version available from the configured registries that satisfies the manifest constraints and the project's supported Rust toolchain. The resolved versions SHALL be recorded in the committed `Cargo.lock`.

#### Scenario: A compatible package update is available before compilation

- **WHEN** the project is prepared for compilation and a Cargo package has a newer version available that satisfies the manifest constraints and supported Rust toolchain
- **THEN** the lockfile is updated to that version before compilation

#### Scenario: No compatible update is available

- **WHEN** the project is prepared for compilation and a package has no newer version compatible with the manifest constraints and supported Rust toolchain
- **THEN** the newest compatible version remains locked
