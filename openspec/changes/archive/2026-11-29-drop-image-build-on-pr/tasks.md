# Tasks

## 1. Restrict the publishing workflow trigger

- [x] 1.1 Remove only the `pull_request` trigger from `.github/workflows/publish-containers.yml`, then inspect its `on.push` filters to confirm `main` and `v*.*.*` remain configured.
- [x] 1.2 Confirm `.github/workflows/ci.yml` still triggers on pull requests to `main` and retains the production API and web image build steps used by integration checks.

## 2. Verify workflow event behavior

- [x] 2.1 Review the workflow diff and validate the YAML to confirm the publisher runs on push events only, with no unrelated workflow or job changes.
