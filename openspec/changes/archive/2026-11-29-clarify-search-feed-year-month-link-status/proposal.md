# Proposal

## Why

Search setup currently presents feed, term, and year as peer fields, making it harder to understand which feed/year a search belongs to. Monthly results only mark months that already have a cloud folder, leaving missing links implicit and making it difficult for operators to spot where a source may need to be configured.

## What Changes

- Present search creation in the order feed, year, then search term while retaining support for any valid year and one search per feed/year.
- Make every month result clearly indicate whether the selected feed has a configured cloud-folder link for that year; explicitly highlight missing links.
- Keep forum discovery and cloud-folder configuration separate. Highlighting a missing link must not create or alter a source.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `feed-management`: Clarify the ordered forum-search setup flow and explicit monthly cloud-folder link status.

## Impact

The Searches page in `web/src/components/searches/SearchManagement.tsx` and its tests need UI changes. The existing results API already returns `source_linked` per month based on the selected search's feed and year, so the change can use that association without coupling discovery to source management.
