# Design

## Context

See `proposal.md` for the observed failure. The API image uses `FROM scratch`, runs as UID:GID `568:568`, and creates `/data` as its writable volume, but provides no `/tmp`. The RSS query orders cached HTML rows and can require SQLite temporary storage. In the published image, the attached database fails without a temporary directory and succeeds with either a writable `/tmp` mount or `SQLITE_TMPDIR=/data`.

## Goals / Non-Goals

**Goals:**
- Keep the scratch image and non-root runtime while allowing SQLite queries to spill temporary data.
- Reproduce the failure in container-level regression coverage without relying on a host `/tmp` directory.

**Non-Goals:**
- Change RSS contents, query ordering, or database schema.
- Add a general-purpose temporary-file API for application code.

## Decisions

### Point SQLite temporary files at `/data`

Set `SQLITE_TMPDIR=/data` in the API runtime image. `/data` is already the writable persistent mount owned by UID:GID `568:568`, and this exact setting made the failing feed request succeed in the published scratch image. SQLite creates temporary files there only when a query needs them and removes them after use.

Alternative: add a world-writable `/tmp` directory to the scratch image. This also fixed the reproduction when mounted at runtime, but requires carrying an extra directory and permissions into the image. Using `/data` avoids adding filesystem structure and matches the deployment's existing writable-path contract.

### Verify the TrueNAS Compose deployment end to end

Add an end-to-end regression that uses `deploy/truenas/compose.yaml` with locally built API and web images, an isolated `.env`, and a temporary `kpapers_data` bind mount owned by UID:GID `568:568`. Start the API and web services without adding `/tmp`, seed enough eligible cached items to exercise SQLite temporary storage, and request the RSS feed through the web proxy. Verify the API container runs as `568:568`, the request returns HTTP 200, and the response contains every expected item. Use a test-only port binding and isolated external `npm` network, and remove those resources after the test.

Keep the generated large-feed fixture as the repeatable CI regression. In addition, validate the reported production failure against the user-supplied `kpapers.sqlite` without adding that database to the repository: copy it into an isolated writable data directory, run the fixed API image as UID:GID `568:568` with `SQLITE_TMPDIR=/data`, and request `/feeds/3d2da160-2f61-4c60-9596-1a9a50840e8b`. Confirm HTTP 200, parse the RSS response, and verify that it contains all eligible items from the supplied database. This exact-database check confirms the fix on the reported case while the generated fixture continues to guard the behavior in CI.

## Risks / Trade-offs

- [Large feeds temporarily use space on the persistent data volume] → SQLite removes temporary files when the query completes; verify cleanup and document that `/data` must remain writable.
- [A small fixture does not force SQLite to spill] → Make the generated integration dataset large enough to reproduce the no-temp-directory failure before applying the fix.

## Migration Plan

No database migration is required. Publish and deploy the updated API image while preserving the existing `/data` volume. Rollback is an image rollback; the previous image retains the same large-feed RSS failure.
