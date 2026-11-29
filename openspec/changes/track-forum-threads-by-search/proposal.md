# Proposal

## Why

Operators currently have to repeat forum searches and manually compare results against a feed's year/month calendar to spot newly opened threads. A protected tracker will maintain that correspondence while keeping thread discovery separate from cloud-folder setup, which happens only after purchase.

## What Changes

- Add a dedicated management page for creating and maintaining one forum search per feed.
- Require both a search term and year before a search can be saved or discovered; associate each search with exactly one existing feed, and each feed with at most one search.
- Discover matching forum threads on one global configurable schedule, defaulting to once per hour, and group discovered threads by month within the configured year.
- Keep discovered thread links as tracking information; do not create, replace, or infer feed month cloud-folder links from them.
- Show discovery status and last-check outcome so operators can see when tracking last succeeded or failed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `feed-management`: Add protected search tracking associated one-to-one with existing feeds, scheduled discovery, and monthly thread results without changing cloud-folder source management.

## Impact

- Protected dashboard navigation and a new directly addressable search-management page.
- Management API, persistent search and discovery-result records, and the background scheduler.
- Forum search integration and parsing of matching thread titles into month/year results.
- Existing feed month source links and PDF discovery remain independent and unchanged.
