# Spec Delta

## MODIFIED Requirements

### Requirement: Run application images without system packages
The API and extractor images SHALL use an Alpine base image containing its bundled musl runtime, SHALL NOT install additional packages with a package manager, and SHALL NOT add `poppler-utils` or a CA certificate package.

#### Scenario: Start the API image
- **WHEN** an operator starts the API image with a writable `/data` volume
- **THEN** the process starts, serves requests, and passes its health check without any packages installed by a package manager beyond the Alpine base image contents

#### Scenario: Fetch an HTTPS provider resource
- **WHEN** the API image fetches an HTTPS resource from a supported provider
- **THEN** the TLS handshake succeeds using certificate roots embedded in the binary

#### Scenario: Extract a PDF with vector graphics
- **WHEN** the API or extractor image processes a PDF containing vector-graphic regions
- **THEN** those regions are rendered without an external rasterizer installed in the image
