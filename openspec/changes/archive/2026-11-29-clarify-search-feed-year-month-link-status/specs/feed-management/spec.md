# Spec Delta

## MODIFIED Requirements

### Requirement: Manage one forum search per feed and year
The protected operator dashboard SHALL provide a separate page to create and manage forum searches associated with existing feeds, with at most one search for each feed and year. The creation flow SHALL guide the operator through selecting a feed, entering any valid year, and entering a search term in that order.

#### Scenario: Create a search for a feed and year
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

#### Scenario: Allow a year without configured cloud folders
- **WHEN** an operator selects an existing feed and enters any valid year, including a year with no configured cloud folders
- **THEN** the system allows the operator to continue creating the search for that feed and year

#### Scenario: Guide search setup in feed, year, term order
- **WHEN** an operator creates or edits a search
- **THEN** the interface presents feed selection before year entry and year entry before search-term entry

#### Scenario: Update or remove a search
- **WHEN** an operator changes or removes a saved search
- **THEN** the system preserves feed identity and existing feed year/month folder configuration

#### Scenario: Change search criteria
- **WHEN** an operator changes a saved search's term, year, or associated feed
- **THEN** the system clears its previously discovered thread matches and discovery outcome so they are not presented as results for the updated search

### Requirement: Keep thread tracking separate from cloud-folder sources
Forum search results SHALL remain tracking records separate from feed month cloud-folder sources. For every search, the results view SHALL show the calendar months for that search's feed and year and clearly distinguish months with a configured cloud-folder source from months without one.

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

#### Scenario: Highlight months missing a cloud-folder source
- **WHEN** an operator views monthly results for a search and a calendar month has no configured cloud-folder source for that search's feed and year
- **THEN** the month remains visible and is explicitly identified as missing a cloud-folder source
- **AND** discovery does not create or change a cloud-folder source
