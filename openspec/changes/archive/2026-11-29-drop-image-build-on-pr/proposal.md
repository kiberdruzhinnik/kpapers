# Proposal

## Why

Pull requests currently run the container publication workflow, which builds and scans the full publish matrix even though pull request integration checks already build the API and web images in CI. Removing that duplicate publisher run reduces redundant work while preserving the PR integration coverage and release image publishing.

## What Changes

- Remove the `pull_request` trigger from the container publishing workflow.
- Keep publication on pushes to `main` and version tags.
- Keep pull request CI, including its API and web image builds for integration checks, unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `container-deployment`: Specify which GitHub events publish container images and preserve PR image builds in CI for integration checks.

## Impact

- `.github/workflows/publish-containers.yml` event triggers.
- `.github/workflows/ci.yml` remains PR-only and retains its API and web image builds.
- `container-deployment` publication requirements.
