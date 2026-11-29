# Spec Delta

## MODIFIED Requirements

### Requirement: Publish application container images
The project SHALL publish publicly pullable API, web, and standalone PDF extractor container images to GitHub Container Registry from the repository's GitHub Actions workflow. All published images SHALL support `linux/amd64` only. The publishing workflow SHALL run for pushes to the default branch and version tags, and SHALL NOT run for pull requests. Pull request integration checks SHALL continue to build the API and web images through the CI workflow.

#### Scenario: Build from the default branch
- **WHEN** a commit is pushed to the default branch
- **THEN** the workflow builds and publishes the API, web, and extractor images with a stable default-branch tag and a commit-specific tag

#### Scenario: Build from a version tag
- **WHEN** a version tag is pushed
- **THEN** the workflow publishes the API, web, and extractor images with that version tag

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
