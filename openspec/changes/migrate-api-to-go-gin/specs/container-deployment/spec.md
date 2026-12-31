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

### Requirement: Publish the extractor image manually
The GHCR `kpapers-extractor` image SHALL publish only after a manual `workflow_dispatch` of `publish-containers.yml`. Pushes to `main` and version tags SHALL continue to publish `kpapers-api` and `kpapers-web` automatically, without building or publishing `kpapers-extractor`. A manual dispatch SHALL build, scan, and publish only `kpapers-extractor` for `linux/amd64` using the selected ref's image tags.

#### Scenario: Push API and web images automatically
- **WHEN** a commit is pushed to `main` or a matching version tag is pushed
- **THEN** the workflow builds, scans, and publishes the API and web images for `linux/amd64`
- **AND** it does not build or publish the extractor image

#### Scenario: Publish the extractor image manually
- **WHEN** a maintainer manually dispatches `publish-containers.yml`
- **THEN** the workflow builds, scans, and publishes only the extractor image for `linux/amd64` using tags generated from the selected ref
- **AND** the API and web image jobs do not run
