# Spec Delta

## ADDED Requirements

### Requirement: Ship API and extractor binaries without dynamic library dependencies
The API and standalone extractor binaries SHALL be statically linked, so that inspecting the shipped executable reports no required shared objects and the process needs no system C runtime, C++ runtime, or native library to start.

#### Scenario: Inspect the shipped API binary
- **WHEN** a maintainer inspects the API binary built for `linux/amd64`
- **THEN** the binary reports no external shared-object dependencies

#### Scenario: Inspect the shipped extractor binary
- **WHEN** a maintainer inspects the standalone extractor binary built for `linux/amd64` or `windows/amd64`
- **THEN** the binary reports no external shared-object or DLL dependencies beyond the platform's system libraries

#### Scenario: Dynamic dependency is reintroduced
- **WHEN** a change adds a dependency that makes a shipped binary link a shared object dynamically
- **THEN** the verification check fails and identifies the binary and the added dependency

### Requirement: Run application images without system packages
The API and extractor images SHALL contain only the application binary and the data it needs at runtime, and SHALL NOT install a package manager, `poppler-utils`, or a CA certificate package.

#### Scenario: Start the API image
- **WHEN** an operator starts the API image with a writable `/data` volume
- **THEN** the process starts, serves requests, and passes its health check without any system package installed

#### Scenario: Fetch an HTTPS provider resource
- **WHEN** the API image fetches an HTTPS resource from a supported provider
- **THEN** the TLS handshake succeeds using certificate roots embedded in the binary

#### Scenario: Extract a PDF with vector graphics
- **WHEN** the API or extractor image processes a PDF containing vector-graphic regions
- **THEN** those regions are rendered without an external rasterizer installed in the image
