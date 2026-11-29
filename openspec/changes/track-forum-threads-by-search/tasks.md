# Tasks

## 1. Persist and discover forum searches

- [x] 1.1 Add an additive SQLite migration for one search per feed, discovered thread records, discovery outcome metadata, and the global discovery interval; verify migrations apply to a fresh database and preserve existing feeds and month sources.
- [x] 1.2 Implement protected management API operations for listing, creating, updating, and removing a feed's search, enforcing required term/year and one-to-one feed association; verify API tests cover validation, conflicts, stale-result clearing when criteria change, and preservation of feed hierarchy.
- [x] 1.3 Implement the Skladchik title-only search adapter using the saved term plus year, date sorting, pagination, bounded public HTTP requests, and the feed's effective proxy; verify fixture-based tests cover Russian month parsing, title/year mismatch, malformed pages, and canonical thread links.
- [x] 1.4 Persist each successful discovery idempotently by canonical thread URL, retain prior rows on failed checks, and expose last attempt/outcome/error; verify repeated and failed discovery tests preserve unique historical matches.

## 2. Schedule discovery and configure its cadence

- [x] 2.1 Extend the background scheduler with one global configurable discovery interval defaulting to 3600 seconds, sequential checks, and duplicate-run prevention; verify scheduler tests cover due/not-due intervals, no configured searches, and independent cloud refresh scheduling.
- [x] 2.2 Add protected management API operations to read and update the global interval with validation; verify API tests cover the default, valid custom interval, and invalid values.
- [x] 2.3 Add global interval controls to the operator settings UI and document the hourly default and custom interval behavior; verify component tests show the saved value and report save failures.

## 3. Add the search tracking page

- [x] 3.1 Add the directly addressable `/manage/searches` route and navigation entry using the existing dashboard shell; verify route tests restore the page on direct navigation and reload.
- [x] 3.2 Build the protected search management view for required term/year and one-to-one feed association, grouped month buckets, thread links, missing months, and latest discovery status; verify component tests cover validation, association conflicts, empty months, multiple results, and failure feedback.
- [x] 3.3 Update the operator guide with search setup, scheduled discovery, and the separate post-purchase cloud-folder step; verify the documented paths and controls match the dashboard.

## 4. Verify the integrated workflow

- [x] 4.1 Add an end-to-end scenario that creates a search for a feed, runs discovery, observes matching and missing months, changes the global interval, and confirms feed cloud-folder sources remain unchanged; verify it passes against the local test environment.
- [x] 4.2 Run the focused backend and web checks for the new functionality and the existing feed-management regression suite; verify the commands complete successfully and record any environment-dependent checks that cannot run.
