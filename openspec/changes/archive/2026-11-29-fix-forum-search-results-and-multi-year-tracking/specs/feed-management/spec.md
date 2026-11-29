# Spec Delta

## MODIFIED Requirements

### Requirement: Manage one forum search per feed
The protected operator dashboard SHALL provide a separate page to create and manage forum searches associated with existing feeds, with at most one search for each feed and year.

#### Scenario: Create a search for a feed
- **WHEN** an operator creates a search with a non-empty search term, a valid year, and an existing feed that has no search for that year
- **THEN** the system saves the search and associates it with that feed and year

#### Scenario: Require the search term and year
- **WHEN** an operator submits a search without a non-empty term or valid year
- **THEN** the system reports validation errors and does not save or run the search

#### Scenario: Keep the initial association one-to-one
- **WHEN** an operator assigns a feed/year pair that already has a search to another search
- **THEN** the system prevents the conflicting association and explains the conflict

#### Scenario: Create searches for multiple years on one feed
- **WHEN** an operator creates searches for different years on the same feed
- **THEN** the system saves each search with its own term and year

#### Scenario: Update or remove a search
- **WHEN** an operator changes or removes a saved search
- **THEN** the system preserves feed identity and existing feed year/month folder configuration

#### Scenario: Change search criteria
- **WHEN** an operator changes a saved search's term, year, or associated feed
- **THEN** the system clears its previously discovered thread matches and discovery outcome so they are not presented as results for the updated search

### Requirement: Discover and track matching forum threads
The system SHALL periodically search using each configured search term and year with title-only forum search and record every parseable matching result, presenting matches grouped by calendar month.

#### Scenario: Discover matching threads
- **WHEN** a scheduled discovery run checks a configured search
- **THEN** it searches using the saved term and year, records matching thread titles and links, and groups matches whose titles identify a month and the configured year under that month

#### Scenario: Capture all visible title-only matches
- **WHEN** the title-only forum results contain matching threads for the configured year, including February, March, and April results shown in the supplied search example
- **THEN** discovery records those threads under their corresponding months instead of leaving those month buckets empty

#### Scenario: Keep multiple matches for one month
- **WHEN** discovery finds more than one matching thread for the same month
- **THEN** the system retains and displays each distinct matching thread under that month

#### Scenario: Ignore titles without a matching month and year
- **WHEN** a search result title does not identify one of the twelve calendar months and the configured year
- **THEN** the result is not assigned to a tracked month

#### Scenario: Show months with no discovered thread
- **WHEN** an operator views a configured search's results
- **THEN** the system distinguishes months with one or more discovered threads from months with no discovered thread

#### Scenario: Make discovery state visible
- **WHEN** an operator views a configured search
- **THEN** the dashboard shows its most recent discovery time and whether that run succeeded or failed

### Requirement: Keep thread tracking separate from cloud-folder sources
Forum search results SHALL remain tracking records separate from feed month cloud-folder sources, while the search results view visually identifies months that have a configured cloud-folder source for the same feed and year.

#### Scenario: Discover a thread before purchase
- **WHEN** a forum thread is discovered for a feed and month
- **THEN** the thread title and link are available in search tracking while the feed month's cloud-folder source remains unchanged

#### Scenario: Add a cloud-folder source after purchase
- **WHEN** an operator separately configures a supported cloud-folder link for a feed month
- **THEN** the existing feed source management and refresh behavior continues to use that cloud-folder link independently of forum search results

#### Scenario: Distinguish cloud-linked months in search results
- **WHEN** an operator views monthly results for a search
- **THEN** each month with a configured cloud-folder source for the search's feed and year is visually distinct from months without a source
- **AND** the visual distinction does not imply that a forum thread was discovered or create or change a cloud-folder source

## ADDED Requirements

### Requirement: Maintain a manual forum-thread URL per search month
The operator dashboard SHALL let an operator maintain one manually supplied forum-thread URL for each month of a saved search, independently of automatic discoveries and cloud-folder sources.

#### Scenario: Add a manual URL for a month with no discovered thread
- **WHEN** an operator saves a valid forum-thread URL for a month with no automatic match
- **THEN** the URL is displayed as a manual thread link in that month's results

#### Scenario: Preserve a manual URL across discovery
- **WHEN** a saved search is discovered again
- **THEN** each manually supplied month URL remains unchanged while automatic thread matches are updated independently

#### Scenario: Edit or remove a manual URL
- **WHEN** an operator edits or removes a month's manual URL
- **THEN** only that month's manual URL changes, and automatic discoveries and other months remain unchanged

#### Scenario: Show a manual URL alongside automatic matches
- **WHEN** a month has both a manually supplied URL and one or more automatic matches
- **THEN** the dashboard identifies the manual URL separately and continues to show each automatic match

#### Scenario: Reject an invalid manual URL
- **WHEN** an operator submits a URL that is not a valid supported forum-thread URL
- **THEN** the dashboard reports a validation error and does not replace the previously saved manual URL
