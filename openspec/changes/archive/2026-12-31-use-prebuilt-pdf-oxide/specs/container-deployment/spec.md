# Spec Delta

## MODIFIED Requirements

### Requirement: Run application images without system packages
The API and extractor images SHALL use a `scratch` runtime base image, SHALL NOT install packages with a package manager, and SHALL contain no shell, external shared libraries, `poppler-utils`, or CA certificate package. The images SHALL run as UID:GID `568:568` with pre-created writable output directories and embedded TLS certificate roots.

#### Scenario: Start the API image
- **WHEN** an operator starts the API image with a writable `/data` volume
- **THEN** the API process starts as UID:GID `568:568`, serves requests, and passes its health check using its built-in healthcheck command with no files or libraries from a base OS

#### Scenario: Fetch an HTTPS provider resource
- **WHEN** the API image fetches an HTTPS resource from a supported provider
- **THEN** the TLS handshake succeeds using certificate roots embedded in the binary

#### Scenario: Extract a PDF with vector graphics
- **WHEN** the API or extractor image processes a PDF containing vector-graphic regions
- **THEN** those regions are rendered in-process without an external rasterizer or any base-image file present

#### Scenario: Extractor container writes to a mounted destination from scratch
- **WHEN** an operator runs the extractor image with a writable mounted output destination
- **THEN** the statically linked extractor binary starts with no dynamic loader or shared library files in the image and writes the expected Markdown output
