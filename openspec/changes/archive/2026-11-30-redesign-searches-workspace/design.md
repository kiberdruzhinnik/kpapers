# Design

## Context

See `proposal.md` for motivation and `specs/feed-management/spec.md` for user-facing requirements. The Searches page already uses `api.searches`, `api.searchResults`, and `api.forumDiscoverySettings`; the results endpoint returns one bucket for each of the twelve months. Search and schedule persistence therefore remain unchanged. The current working-tree component contains the approved layout direction, while its component tests still assert feed-first setup and month cards.

## Goals / Non-Goals

**Goals:**
- Make year the first setup choice and make available feeds respond to that year.
- Keep the shared discovery schedule legible without stretching it to the full create-form height.
- Show the selected search's monthly results as a semantic table and bring the table into the initial desktop view sooner.
- Preserve thread discovery, cloud-folder status, and manual URL controls as separate concepts.

**Non-Goals:**
- Change forum search, scheduling, persistence, API response shapes, or cloud-folder configuration.
- Change the tracked-search selection model or add sorting, filtering, or pagination.
- Replace the existing design system or add a table component dependency.

## Decisions

1. **Derive available feeds from the selected year.** Keep the existing uniqueness rule and feed data source. Reuse the existing year-dependent `feedOptions` calculation, present the year control first, then show only feeds that can be associated with that year. While editing, keep the current feed available. This avoids adding a new availability endpoint or duplicating server validation.
   - Alternative: retain feed-first setup and ask the operator to change year after choosing a feed. Rejected because the approved flow is explicitly year-first and users need to see the available feeds for that year.

2. **Use a semantic table for monthly results.** Render the API's twelve month buckets as rows with columns for month, discovered threads, cloud-folder state, and manual thread URL controls. Keep manual URLs labelled separately from automatic matches. Use a bounded horizontal-scroll wrapper at narrow widths so table columns remain readable without causing page-level horizontal overflow.
   - Alternative: keep month cards or convert them into a mobile card grid. Rejected because the operator asked for months in a table; the table remains the primary representation at every size.

3. **Keep the global schedule on the Searches page, but compact it.** Retain the clear global scope, seconds unit, allowed interval, and save action. Keep the card sized to its content instead of allowing grid stretching to add blank space. Do not relocate it into per-search controls or Settings.
   - Alternative: move schedule configuration to Settings. Rejected because it is currently part of the search-management workflow and moving it would change navigation and expectations.

4. **Compact the setup region to expose results sooner.** Keep year and available-feed controls together, then place the term and create action on one row when space permits. Let the schedule card size itself, and preserve responsive stacking. At a 1440x900 desktop viewport, verify that the selected-search summary and the monthly table heading are visible before scrolling, with the top of the table in view when the surrounding shell permits.
   - Alternative: make search creation collapsible. Rejected because that adds a new interaction and can hide a primary action.

5. **Keep API behavior and validation authoritative.** The browser continues to submit the same `{ feed_id, term, year }` payload and use existing interval and manual-URL endpoints. Client-side options improve guidance; backend uniqueness, year, interval, and URL validation remain the source of truth.

## Risks / Trade-offs

- **[The table is wider than a small viewport]** → Keep the scroll region around the table only, preserve a clear column header, and verify no page-level horizontal overflow.
- **[Manual URL fields make rows dense]** → Keep labels available to assistive technology, use month-specific accessible names, and keep actions in the same row as their URL input.
- **[The approved setup order differs from the previous requirement]** → Update the complete `Manage one forum search per feed and year` requirement in the delta spec and align component tests with that order.
- **[Initial-viewport visibility depends on shell and viewport height]** → Check the defined desktop viewport with the real management shell; do not remove useful controls or data to satisfy a canvas-only screenshot.

## Migration Plan

No data or API migration is required. Deploy the UI and updated tests together. Roll back by restoring the prior Searches component; saved searches, discovered threads, manual URLs, and schedule settings remain compatible.
