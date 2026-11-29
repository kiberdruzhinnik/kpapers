# Design

## Context

See proposal.md for motivation. The publishing workflow currently declares both `pull_request` and `push` triggers. The PR-only CI workflow independently builds the production API and web images for integration checks. The existing `container-deployment` publication requirement is the capability contract for image publishing.

## Goals / Non-Goals

**Goals:**
- Make publisher invocation match the existing main-branch and version-tag release paths.
- Preserve PR integration image builds in CI.

**Non-Goals:**
- Change image contents, tags, scanning, publishing permissions, or CI integration behavior.
- Add extractor image builds to PR CI.

## Decisions

- Remove only the `pull_request` event declaration from `publish-containers.yml`. Keep the existing `push` branch and tag filters, so publication remains tied to pushes to `main` and version tags.
- Leave `ci.yml` unchanged. Its `pull_request` trigger and API/web image build steps provide the image builds required by integration checks.
- Do not add conditional logic to the publisher jobs. With no PR event trigger, the workflow no longer starts for PRs, while the existing event guards remain compatible with push and tag runs.

## Risks / Trade-offs

- [Future maintainers may reintroduce publisher PR builds while changing workflow triggers] → Keep the event boundary explicit in the container-deployment spec and verify both workflows' trigger and build declarations during implementation.

## Migration Plan

No data or service migration is needed. After the workflow change lands, pushes to `main` and version tags continue to publish as before; PR integration image builds continue through CI. Rollback consists of restoring the `pull_request` event entry if publisher runs on PRs are needed again.
