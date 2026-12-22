# Spec Delta

## ADDED Requirements

### Requirement: Build standalone extractor binaries on demand
The project SHALL provide a GitHub Actions workflow that builds the `kpapers-extract` CLI as a standalone binary for `linux/amd64`, `windows/amd64`, and `macos/arm64`. The workflow SHALL run only when manually dispatched and SHALL publish each platform's binary as a separate workflow artifact. It SHALL NOT run on pushes, tags, schedules, or pull requests, and SHALL NOT create a release.

#### Scenario: Manually dispatch the binary build
- **WHEN** a maintainer manually runs the binary build workflow
- **THEN** the workflow builds the extractor for linux amd64, windows amd64, and macos arm64 and attaches one artifact per platform to the run

#### Scenario: No automatic trigger
- **WHEN** a commit is pushed, a tag is created, a pull request is opened, or a schedule elapses
- **THEN** the binary build workflow does not run

#### Scenario: One platform fails
- **WHEN** the build for one platform fails
- **THEN** the remaining platforms still build and upload their artifacts

### Requirement: Run standalone extractor binaries without poppler
Standalone extractor binaries SHALL NOT bundle `poppler`. When `pdftoppm` is not available on `PATH`, the binary SHALL still extract Markdown from PDFs and SHALL skip only the rendering of vector-graphic regions.

#### Scenario: Extract without pdftoppm installed
- **WHEN** a user runs a standalone binary on a host without `pdftoppm` and passes a supported source and output path
- **THEN** extraction completes and Markdown is written, without rendered vector-graphic regions

#### Scenario: Extract with pdftoppm installed
- **WHEN** a user runs a standalone binary on a host where `pdftoppm` is on `PATH`
- **THEN** vector-graphic regions are rendered as they are in the container image

#### Scenario: Document the optional dependency
- **WHEN** a user reads the extractor CLI guide
- **THEN** it states that the binaries are built manually, are not bundled with `poppler`, and skip vector regions without `pdftoppm`
