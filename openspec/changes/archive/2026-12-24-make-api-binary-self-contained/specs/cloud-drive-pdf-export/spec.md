# Spec Delta

## ADDED Requirements

### Requirement: Render vector-graphic regions in-process
The extractor SHALL rasterize vector-graphic regions with the PDF renderer compiled into the binary. It SHALL NOT require an external rasterizer on `PATH`, and it SHALL render these regions on every supported platform rather than skipping them when a rendering tool is absent.

#### Scenario: Extract on a host with no rendering tools
- **WHEN** a user runs a standalone binary on a host where no external PDF rasterizer is installed and passes a supported source and output path
- **THEN** extraction completes and Markdown is written with vector-graphic regions rendered

#### Scenario: Vector rendering matches across distributions
- **WHEN** the same PDF is extracted by the container image and by a standalone binary
- **THEN** vector-graphic regions are rendered by the same embedded renderer in both cases

#### Scenario: Document the rendering behavior
- **WHEN** a user reads the extractor CLI guide
- **THEN** it states that vector-graphic regions are rendered in-process and lists no external rasterizer prerequisite

## REMOVED Requirements

### Requirement: Run standalone extractor binaries without poppler
**Reason**: The extractor no longer spawns `pdftoppm`; vector-graphic regions are rendered by the embedded `pdf_oxide` renderer, so there is no optional external rasterizer to document or degrade around.
**Migration**: Remove `poppler-utils` from build and runtime images and from host prerequisite instructions. Users who installed `poppler` only for vector rendering can uninstall it; output for those regions now comes from the embedded renderer.
