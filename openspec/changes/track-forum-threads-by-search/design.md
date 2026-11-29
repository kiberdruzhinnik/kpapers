# Design

## Context

See `proposal.md` for motivation and `specs/feed-management/spec.md` for behavior. The current Rust/Axum service stores feeds and cloud-folder months in SQLite, protects `/api/management/*` with the operator session middleware, and runs a background scheduler. The React dashboard uses direct `/manage/...` routes. Public forum search results can be fetched without forum credentials.

## Goals / Non-Goals

**Goals:**

- Reuse the existing management, persistence, proxy, and scheduler patterns.
- Keep forum search results and cloud-folder ingestion as independent lifecycles.
- Make discovery repeatable and idempotent so each schedule run adds newly found threads without duplicating prior ones.

**Non-Goals:**

- Downloading or processing purchased content from a forum thread.
- Automatically adding or changing a feed's year/month records or cloud-folder links.
- Supporting multiple forum platforms in this change.

## Decisions

### Store a distinct search tracker and thread results

Add a search record associated with one feed, with a unique constraint on `feed_id`; store the required term, year, discovery timestamps, latest outcome, and error summary. Store each discovered thread separately with its title, canonical URL, parsed month, and first/last-seen timestamps. Enforce uniqueness by search and canonical thread URL and upsert on repeat discovery. Keep results that are absent from a later response so a temporary forum indexing or fetch issue does not erase the tracking history.

This data stays separate from `feed_years`, `feed_months`, and `source_documents`. Search results therefore remain visible before purchase and cannot accidentally start cloud refresh or publication.

When the operator changes a search term, year, or feed association, clear that search's prior results and last-discovery state in the same transaction as the update. This prevents old matches from appearing under new criteria; ordinary repeated discovery continues to retain historical matches.

### Build a Skladchik title-only query from the required term and year

Use the supplied Skladchik search URL semantics: search for the term plus year, sort by date, and set title-only search. Submit the public XenForo form using its `keywords`, `order`, and `title_only` fields; its results URL renders those choices as `q`, `o`, and `c[title_only]`. Keep the origin and query construction in one forum adapter rather than storing generated URLs as the search's identity. Parse result rows and pagination from the public HTML response; identify Russian month names and the configured year in thread titles. Ignore rows that do not identify a month in that year. Canonical thread URLs are the stable result identity and are exposed as links in the management page.

The supplied hostname should be isolated as adapter configuration so a hostname change does not require rewriting saved search records. Use the existing feed's effective proxy configuration for requests. Set bounded request timeouts and treat non-success responses or unparseable result pages as a failed check.

### Extend the existing scheduler with a global discovery interval

Persist the global interval in `application_settings`, defaulting to 3600 seconds when no value exists. Expose it through protected management settings endpoints and validate custom intervals as positive bounded durations. Extend the existing scheduler tick to enqueue due discovery work independently of cloud-folder refresh jobs. Track the due/last-run state globally so the configured interval applies to all searches uniformly; avoid overlapping runs for the same search.

The schedule is an elapsed interval, not a cron expression. This is the simplest match for the requested hourly default and custom cadence. Use one discovery worker path to fetch searches sequentially so one schedule run does not create an uncontrolled burst of forum requests.

### Add a separate dashboard route and view

Add a directly addressable protected `/manage/searches` page and navigation item. The page lets the operator create or edit the required term/year and choose an unassigned feed, then presents the selected feed's twelve month buckets with discovered thread links, empty-month state, and latest discovery outcome. Keep association rules enforced by the API as well as the form. The page does not embed or modify the cloud-folder month-linking form.

### Preserve prior results when a check fails

Commit newly parsed results only after a complete successful fetch and parse. On failure, retain existing result rows, update last attempt/outcome/error, and show the error in the dashboard. This prevents an outage or changed forum markup from appearing as twelve missing months.

## Risks / Trade-offs

- [The forum can change its HTML, pagination, or title conventions] → Keep parsing isolated in one adapter, add fixture-driven parsing coverage, and surface failed checks without clearing prior matches.
- [Frequent polling can be rate-limited by the forum] → Use a single global interval, sequential searches, bounded requests, and a reasonable maximum interval configuration; make the last check visible.
- [A thread title can use an unexpected month spelling or omit the year] → Initially recognize Russian month forms and require the configured year; unmatched results remain unassigned rather than being placed in the wrong bucket.
- [A search result can disappear temporarily or be removed] → Preserve previously discovered thread records and make first-seen/last-seen state available for later UI decisions.
- [The forum hostname can change] → Centralize the origin in adapter configuration rather than persisting it per search.

## Migration Plan

Add tables and global interval defaults with an additive SQLite migration; existing feeds, month sources, refresh jobs, and RSS behavior remain untouched. The new dashboard and API can be deployed with no configured searches, so the discovery worker has no work until the operator creates one. Rollback can remove the new routes and worker behavior while leaving the additive tables/settings unused; no existing feed data needs conversion.
