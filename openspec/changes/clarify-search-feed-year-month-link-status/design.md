# Design

## Context

See `proposal.md` for motivation and `specs/feed-management/spec.md` for the behavior contract. The current form renders feed, search term, and year as peer controls. The results endpoint already returns twelve calendar-month buckets and marks `source_linked` using the saved search's feed ID and year.

## Goals / Non-Goals

**Goals:**

- Make search setup read and operate in feed, year, term order.
- Make cloud-folder presence or absence easy to scan for every month in the selected search context.
- Reuse the existing feed/year association and monthly source flag.

**Non-Goals:**

- Restricting years to years already configured under a feed.
- Changing forum discovery, search persistence, or cloud-folder management behavior.
- Adding an action that creates or edits a cloud-folder link from discovery results.

## Decisions

### Order the form controls as a guided sequence

Present feed first, year second, and term third in a clear vertical sequence. Keep the year as a validated numeric input with the existing 1–9999 range so an operator can search a year without configured cloud folders. Editing a saved search uses the same order with its current values filled in.

**Alternative considered:** Keep all three fields in one row and rely on their labels. Rejected because the current peer layout does not communicate the selection dependency or setup order.

### Use the result's feed/year context for month status

Keep all twelve months in the result grid. Render an explicit status on each month card: cloud folder linked when `source_linked` is true, and no cloud folder when false. Keep the selected feed and year prominent above the grid so the operator can tell which feed/year each month's status describes. Use text labels and accessible semantics rather than color alone.

**Alternative considered:** Request feed months separately in the browser and join them to results. Rejected because the results endpoint already computes the correct association and a second request would duplicate matching logic.

### Keep cloud-folder changes in feed management

The missing-source state is informational. It does not add a cloud-folder link, modify the feed hierarchy, or change automatic discovery behavior. Operators continue to add a source through existing feed management.

**Alternative considered:** Add an inline link-creation action to each missing month. Rejected because the agreed behavior is to highlight missing months, and source configuration remains a separate operation.

## Risks / Trade-offs

- [A visual distinction based only on color may be missed or inaccessible] → Render explicit linked/missing text and preserve clear month labels.
- [A search year may have no configured months] → Still render all twelve month statuses, making the lack of sources visible without preventing discovery.

## Migration Plan

No database or API migration is required. Deploy the web UI change with the existing results API. Rollback consists of restoring the previous UI; stored search and source data remain unchanged.
