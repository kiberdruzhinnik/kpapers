# Design

## Context

See `proposal.md` for motivation and `specs/feed-management/spec.md` for the required behavior. Forum searches are currently unique by `feed_id`; discovered threads belong to a search record, so changing the uniqueness rule can retain each search and its history. The results API returns twelve month buckets, but does not report whether the corresponding feed/year/month has a configured source. The supplied MHTML has a logged-in title-only result page with twelve rows, while the application's unauthenticated title-only request returns nine; authenticated forum access is out of scope, so operators need a persistent way to enter known URLs for missing months.

## Goals / Non-Goals

**Goals:**

- Keep the forum query title-only and reliably record all parseable rows and pages returned for a search, including the February–April rows shown in the supplied screenshot.
- Keep one search record per feed/year and preserve existing search IDs, discovered thread records, and search history through migration.
- Let operators save one manual thread URL per search month, including empty months, and retain it independently of rediscovery.
- Make the cloud-source association available to the results UI and visibly distinguish linked months accessibly.
- Organize the search controls so a feed can be selected for additional years without allowing duplicate searches for the same feed/year.

**Non-Goals:**

- Searching thread bodies or accepting unrelated results from broader forum queries.
- Storing forum login credentials or session cookies, or making authenticated forum requests.
- Creating, changing, or inferring cloud-folder sources from discovered forum threads.
- Changing RSS publication eligibility or feed identity.

## Decisions

### Keep title-only retrieval and reproduce the missing rows with a fixture

Retain the title-only query parameter. Add a regression fixture representing the supplied twelve-result page, including highlighted title fragments, the three missing months, and pagination markup where applicable. Trace the request, redirect, page selection, and parsing against that fixture and the live response shape, then correct the failing retrieval or parsing behavior. Do not compensate by searching thread content. Preserve deduplication by canonical thread URL and the existing month/year title checks.

**Alternative considered:** Search all forum content as a fallback. Rejected because it can return unrelated candidates and violates the title-only requirement.

### Enforce uniqueness at the feed/year pair

Replace the database uniqueness constraint on `feed_id` with a composite uniqueness constraint on `(feed_id, year)`. Keep each search's stable ID so its discovered threads and history remain associated. Apply the same pair check in create/update API behavior. Update form availability based on both selected feed and year; a feed with a search in one year remains selectable for another year.

**Alternative considered:** Permit multiple searches for one feed/year. Rejected; the confirmed rule is one term for one year.

### Return cloud-source association with monthly results

Derive a source-linked flag for each month from the search's feed ID and year and the corresponding configured feed month. Include this state in the monthly results response so the UI does not infer source state from discovered threads. Render a clear badge or equivalent accessible label in each month card; do not rely on color alone.

**Alternative considered:** Fetch the complete feed hierarchy separately in the browser and join it to results. Rejected because it duplicates matching logic in the UI and adds a second asynchronous dependency to the results view.

### Store manual thread URLs separately from discoveries

Add a table keyed by `(search_id, month)` for one manually supplied thread URL per search month. The search ID already scopes the feed and year. Return the manual URL with that month's result data, and expose operator actions to set, edit, or clear it. Keep it separate from `discovered_threads` so rediscovery upserts cannot overwrite it and so a manual URL is not represented as an automatically discovered thread. Validate that the submitted value is an HTTPS URL on a supported forum host with a thread path.

Display the manual link with an explicit label, including when there are no automatic matches. If automatic matches exist for the same month, show the manual link alongside them and preserve all discovered entries.

**Alternative considered:** Insert operator-supplied URLs into `discovered_threads`. Rejected because discovery owns that table's identity and timestamps, and subsequent runs could duplicate or overwrite manual records.

### Present searches by feed and year

Keep each search independently editable and removable, but include feed and year prominently in the saved-search navigation. Grouping or sorting records by feed and year should preserve direct selection and make separate years on the same feed easy to scan.

**Alternative considered:** Keep a feed-only selection control. Rejected because it hides the distinction needed to manage multiple year records.

## Risks / Trade-offs

- [Forum markup or response varies from the supplied screenshot] → Keep a representative fixture and cover highlighted title markup, all twelve month examples, and pagination; report discovery failure rather than silently treating an unparsed page as empty.
- [Manual URL is mistyped or points outside the forum] → Validate supported HTTPS forum-thread URLs and provide a clear edit or remove action.
- [Database migration loses search history] → Preserve existing search IDs and rows; only replace the uniqueness constraint, and verify existing discovered-thread foreign keys remain intact.
- [Linked-month styling is ambiguous] → Use visible text or an accessible badge in addition to any color or border treatment.
- [A linked source is archived] → Define the source-linked flag from the configured month record, not from thread discovery; keep archive/publication semantics unchanged.

## Migration Plan

1. Add forward SQLite migrations that replace the search uniqueness constraint with `(feed_id, year)` and add the manual month URL table, preserving existing search and discovered-thread IDs and data.
2. Deploy API and UI changes that understand multiple year searches, manual month URLs, and the monthly source-linked flag.
3. Rollback by redeploying the prior application only if the database can be restored to the former one-search-per-feed constraint; first remove any additional year search records or restore a pre-migration backup. The migration itself should not discard records automatically.

## Open Questions

None.
