# Proposal

## Why

The current GHCR API image returns an empty 500 for `GET /feeds/3d2da160-2f61-4c60-9596-1a9a50840e8b` when its complete set of cached items is queried. The failure reproduces with the supplied `kpapers.sqlite` database in the published `scratch` image and disappears when SQLite's temporary-file directory is made writable, so larger RSS queries currently fail because the image has no usable SQLite temporary storage.

## What Changes

- Configure the API container to direct SQLite temporary files to the writable `/data` volume.
- Add an end-to-end regression that runs the TrueNAS Compose deployment with a data directory owned by UID:GID `568:568`, no `/tmp`, and a large RSS feed, then verifies the feed through the web proxy.
- Verify the exact failing feed request against the supplied database with the fixed API image and confirm it returns a successful RSS response.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `container-deployment`: require the API container to provide SQLite with an accessible writable temporary-file directory so queries that spill temporary data continue to work in the scratch image.

## Impact

- `Dockerfile.api` runtime environment.
- TrueNAS Compose end-to-end coverage for the API identity, `/data` bind mount, and proxied RSS response.
- `openspec/specs/container-deployment/spec.md` deployment requirements.
