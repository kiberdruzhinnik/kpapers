# container-deployment Specification

## Purpose

Configures how the web container locates the API service so Nginx can proxy API routes to it, and reports a clear startup error when the configured endpoint is missing or invalid.

## Requirements

### Requirement: Require a configurable API URL for the web container
The web container SHALL require a valid `API_URL` environment variable identifying the API service endpoint and use it for all Nginx routes proxied to the API. If `API_URL` is missing or invalid, the web container SHALL report a clear configuration error and SHALL NOT start Nginx.

#### Scenario: Configure a differently named API service
- **WHEN** an operator sets `API_URL` to the reachable internal API URL such as `http://kpapers-api:8080`
- **THEN** the web container starts and Nginx proxies API routes to that endpoint

#### Scenario: Missing API_URL
- **WHEN** the web container starts without `API_URL`
- **THEN** startup reports that `API_URL` is required and Nginx does not start

#### Scenario: Invalid API_URL
- **WHEN** the web container starts with an invalid `API_URL`
- **THEN** startup reports a clear configuration error and Nginx does not start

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

### Requirement: Provide a pdf_oxide TrueNAS Compose deployment example
The project SHALL provide a Compose example that deploys only the API and web images from GHCR and loads operator configuration from a colocated `.env` file. The web service SHALL join the stack's default network and an externally managed `npm` network. The API SHALL extract PDF text with `pdf_oxide` in-process, without a Marker worker or Pdfium native runtime.

#### Scenario: Start the deployment
- **WHEN** an operator supplies the required values in `.env` and starts the Compose project
- **THEN** Compose pulls the published API and web images, starts the web service after the API is healthy, and connects the web service to the `npm` network

#### Scenario: Preserve application data
- **WHEN** the Compose project is stopped, recreated, or its images are updated
- **THEN** the API database remains stored under `./kpapers_data` mounted at `/data`, and the `.env` configuration remains available to the API

#### Scenario: Connect web traffic through Nginx Proxy Manager
- **WHEN** the web service starts
- **THEN** it joins both the Compose default network and the externally managed `npm` network so Nginx Proxy Manager can reach it by service name

#### Scenario: Extract PDFs with pdf_oxide
- **WHEN** an operator starts the TrueNAS deployment with its default configuration
- **THEN** the API extracts eligible PDFs with `pdf_oxide` without a separate extraction worker or Pdfium native runtime

#### Scenario: Write data using the TrueNAS app identity
- **WHEN** the API image runs with a TrueNAS dataset or volume configured for the conventional `app` UID:GID `568:568`
- **THEN** the API process can read and write its database under `/data` as UID:GID `568:568`

#### Scenario: Configure operator credentials
- **WHEN** an operator configures the deployment
- **THEN** the example identifies the required operator password hash and session signing key settings and keeps their values outside the Compose file

#### Scenario: Update the deployment
- **WHEN** an operator requests the latest published images and recreates the services
- **THEN** Compose updates the running deployment while retaining the `./kpapers_data` database and `.env` configuration

### Requirement: Preserve and migrate production database state across updates
Every application update SHALL preserve existing database data and schema compatibility, or provide and apply a versioned database migration before the updated API serves requests.

#### Scenario: Update without a schema change
- **WHEN** an operator updates to a release that does not change the database schema
- **THEN** the new API remains compatible with the existing database and preserves its data

#### Scenario: Update with a schema change
- **WHEN** an operator updates to a release that changes the database schema
- **THEN** the release includes an ordered database migration that runs before the API serves requests and preserves existing user data

#### Scenario: Migration fails
- **WHEN** a database migration cannot be applied
- **THEN** the API does not start serving against the incompatible schema and reports the migration failure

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

### Requirement: Provide writable SQLite temporary storage in the API image
The API container SHALL configure SQLite to use a writable temporary-file directory available to the API process, including when the image has no system temporary directory.

#### Scenario: RSS query spills temporary data in the scratch image
- **WHEN** an RSS feed query needs temporary storage while reading a large set of cached items
- **THEN** the API completes the query and returns the feed instead of failing because SQLite cannot create a temporary file

#### Scenario: API process uses its configured temporary directory
- **WHEN** the API runs as its non-root container identity with the standard writable `/data` volume
- **THEN** SQLite temporary files can be created and removed without requiring a writable root filesystem

#### Scenario: TrueNAS Compose serves a large RSS feed as UID 568
- **WHEN** the TrueNAS Compose deployment runs with its `kpapers_data` bind mount owned by UID:GID `568:568` and an RSS query needs temporary storage
- **THEN** the API can write SQLite temporary files under `/data` and the web proxy returns all eligible RSS items

#### Scenario: Supplied failing feed succeeds with SQLite temporary storage
- **WHEN** the API serves `GET /feeds/3d2da160-2f61-4c60-9596-1a9a50840e8b` using the supplied `kpapers.sqlite` database and SQLite temporary storage is configured under writable `/data`
- **THEN** the request returns HTTP 200 with a valid RSS response containing all eligible items instead of the observed HTTP 500
