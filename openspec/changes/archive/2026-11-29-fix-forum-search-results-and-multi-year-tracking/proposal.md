# Proposal

## Why

The logged-in forum page shows twelve title-only results for the supplied search, while the application's unauthenticated request returns nine. Operators need to add known thread URLs for months absent from the application's results, distinguish cloud-linked months, and track the same feed across multiple years.

## What Changes

- Keep title-only unauthenticated forum discovery and record every parseable matching result returned to the application.
- Let an operator add, edit, or remove one manual forum-thread URL per search month so known links can fill months missing from automatic results; manual URLs persist across rediscovery.
- Visually identify which month buckets correspond to cloud-linked sources for the search's feed and year.
- Allow one saved forum search per feed/year, so a feed can be configured for multiple years while each year has one search term.
- Present saved searches in a layout that makes multiple years for a feed easy to manage.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `feed-management`: Correct title-only discovery of month-matched threads, associate month results visually with configured cloud sources, and allow one search per feed/year instead of one search per feed.

## Impact

The change affects forum search discovery and persistence in `src/forum_search.rs` and the search schema migrations; search result and management APIs; and the protected Searches page in `web/src/components/searches/SearchManagement.tsx`. Existing feeds with a saved search must retain that search and its discovery history during migration. Manual thread URLs are stored separately from automatic discoveries and cloud-folder sources.
