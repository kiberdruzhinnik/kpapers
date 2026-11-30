# Proposal

## Why

The Searches workspace makes annual tracking harder to scan: feed selection precedes year selection, the discovery schedule occupies too much visual weight, and month cards push the year’s results below the initial view. The approved redesign makes the year the first choice and presents all monthly results in a compact table.

## What Changes

- Guide search creation through year, available feed for that year, then search term.
- Present the twelve calendar months as rows in a table, with discovered threads, cloud-folder linkage, and manual thread URL controls kept distinct.
- Refine the global discovery schedule card and compact the setup area so selected-search results appear sooner.
- Preserve existing search, discovery, manual URL, and schedule behavior.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `feed-management`: change the Searches setup order and specify the monthly results table presentation.

## Impact

- Affected UI: `web/src/components/searches/SearchManagement.tsx` and its component tests.
- The existing forum-search API already returns all twelve months and the existing schedule settings endpoint remains sufficient. No API, persistence, or dependency changes are expected.
