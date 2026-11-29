# Tasks

## 1. Support one search per feed and year

- [x] 1.1 Add a forward migration replacing the unique `feed_id` constraint with a unique `(feed_id, year)` constraint; verify migration preserves existing search rows, IDs, and discovered-thread records.
- [x] 1.2 Update search create/update validation and conflict handling to enforce one search per feed/year; verify API coverage for same-feed different-year success and same-feed same-year conflict.

## 2. Capture all title-only forum results

- [x] 2.1 Add a representative forum HTML fixture for the supplied twelve-result page, including February, March, April, highlighted title fragments, and pagination as applicable; verify the fixture includes the exact title-only response structure.
- [x] 2.2 Verify title-only parsing records every parseable matching row in the supplied twelve-row fixture, including February–April; verify discovery remains unauthenticated and title-only and does not broaden to thread-content search.

## 3. Show cloud-linked months in search results

- [x] 3.1 Extend monthly search results with a source-linked state derived from the search feed, year, and month; verify months with and without a configured source return the correct state.
- [x] 3.2 Render an accessible linked-source indicator on each corresponding month card; verify the search UI distinguishes linked and unlinked months without changing cloud sources or thread matches.

## 4. Manage searches across multiple years

- [x] 4.1 Update search form availability and validation to allow a feed to be reused for a different year while preventing duplicate feed/year pairs; verify create and edit flows in UI coverage.
- [x] 4.2 Rework saved-search navigation to make feed and year distinct and easy to scan; verify multiple searches for one feed remain independently selectable, editable, and removable.

## 5. Maintain manual thread URLs by month

- [x] 5.1 Add persistent storage and management API for one validated manual thread URL per search/month; verify add, edit, remove, scope isolation, and preservation across rediscovery.
- [x] 5.2 Return manual URLs with monthly results and add accessible set/edit/remove controls, including for empty months; verify manual links appear separately alongside automatic matches.
