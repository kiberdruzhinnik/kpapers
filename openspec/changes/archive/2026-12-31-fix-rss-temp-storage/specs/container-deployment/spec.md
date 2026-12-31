# Spec Delta

## ADDED Requirements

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
