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

### Requirement: Publish application container images
The project SHALL publish publicly pullable API, web, and standalone PDF extractor images to GHCR. All published images SHALL support `linux/amd64`. Pushes to the default branch and version tags SHALL automatically build, scan, and publish the API and web images only. The extractor image SHALL publish only after a manual `workflow_dispatch` of `publish-containers.yml`. The publishing workflow SHALL NOT run for pull requests; pull request integration checks SHALL continue to build the API and web images through CI.

#### Scenario: Build from the default branch
- **WHEN** a commit is pushed to the default branch
- **THEN** the workflow builds, scans, and publishes the API and web images for `linux/amd64`
- **AND** it does not build or publish the extractor image

#### Scenario: Build from a version tag
- **WHEN** a version tag is pushed
- **THEN** the workflow publishes the API and web images with that version tag
- **AND** it does not build or publish the extractor image

#### Scenario: Publish the extractor image manually
- **WHEN** a maintainer manually dispatches `publish-containers.yml`
- **THEN** the workflow builds, scans, and publishes only the extractor image for `linux/amd64` using tags generated from the selected ref
- **AND** the API and web image jobs do not run

#### Scenario: Pull published images without authentication
- **WHEN** a deployment host pulls a published API, web, or extractor image from GHCR
- **THEN** the image is publicly accessible without registry credentials

#### Scenario: Pull the extractor image on amd64
- **WHEN** a host running `linux/amd64` pulls a published extractor image tag
- **THEN** the container registry provides an image that runs on that architecture

#### Scenario: Pull the extractor image on arm64
- **WHEN** a host running `linux/arm64` pulls a published extractor image tag
- **THEN** the container registry does not provide an image variant for that architecture

#### Scenario: Pull request runs CI integration image builds
- **WHEN** a pull request targets the default branch
- **THEN** the publishing workflow does not run, while the PR-only CI workflow builds the API and web images for integration checks
