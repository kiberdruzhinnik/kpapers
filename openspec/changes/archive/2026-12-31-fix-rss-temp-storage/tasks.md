# Tasks

## 1. Configure SQLite temporary storage

- [x] 1.1 Set `SQLITE_TMPDIR=/data` in the API runtime image and verify the built image exposes the setting and passes its health check as UID:GID `568:568`.

## 2. Cover large RSS feeds in container integration

- [x] 2.1 Add an end-to-end regression that runs `deploy/truenas/compose.yaml` with locally built API and web images, an isolated data directory owned by UID:GID `568:568`, and no `/tmp`; verify the API runs as `568:568` and serves all expected RSS items through the web proxy.
- [x] 2.2 Add a generated database fixture large enough to force SQLite temporary storage and wire the TrueNAS Compose regression into the container integration workflow; verify the test fails without a writable SQLite temp directory and passes with `SQLITE_TMPDIR=/data`.
- [x] 2.3 Run the fixed API image with the supplied `kpapers.sqlite` database as UID:GID `568:568`, request `/feeds/3d2da160-2f61-4c60-9596-1a9a50840e8b`, and verify HTTP 200 with a valid RSS response containing all eligible items.
