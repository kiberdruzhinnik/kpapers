# Spec Delta

## ADDED Requirements

### Requirement: Manage one forum search per feed
The protected operator dashboard SHALL provide a separate page to create and manage a forum search associated with an existing feed.

#### Scenario: Create a search for a feed
- **WHEN** an operator creates a search with a non-empty search term, a valid year, and an existing feed that has no search
- **THEN** the system saves the search and associates it with that feed

#### Scenario: Require the search term and year
- **WHEN** an operator submits a search without a non-empty term or valid year
- **THEN** the system reports validation errors and does not save or run the search

#### Scenario: Keep the initial association one-to-one
- **WHEN** an operator assigns a feed that already has a search, or assigns a search to a feed that already has a different search
- **THEN** the system prevents the conflicting association and explains the conflict

#### Scenario: Update or remove a search
- **WHEN** an operator changes or removes a saved search
- **THEN** the system preserves feed identity and existing feed year/month folder configuration

#### Scenario: Change search criteria
- **WHEN** an operator changes a saved search's term, year, or associated feed
- **THEN** the system clears its previously discovered thread matches and discovery outcome so they are not presented as results for the updated search

### Requirement: Discover and track matching forum threads
The system SHALL periodically search for threads matching each configured search term and year, and present matches grouped by calendar month.

#### Scenario: Discover matching threads
- **WHEN** a scheduled discovery run checks a configured search
- **THEN** it searches using the saved term and year, records matching thread titles and links, and groups matches whose titles identify a month and the configured year under that month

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

### Requirement: Configure a global forum discovery schedule
The operator SHALL be able to configure one global schedule for forum search discovery, defaulting to an hourly interval.

#### Scenario: Use the default discovery schedule
- **WHEN** no custom discovery interval has been configured
- **THEN** the system schedules forum discovery once per hour

#### Scenario: Configure a custom discovery interval
- **WHEN** an operator saves a valid custom global discovery interval
- **THEN** all configured searches use that interval for subsequent scheduled discovery

#### Scenario: Apply a schedule only to configured searches
- **WHEN** a scheduled discovery run is due
- **THEN** the system checks only saved searches that have both a term and year and are associated with a feed

### Requirement: Keep thread tracking separate from cloud-folder sources
Forum search results SHALL be tracking records and SHALL NOT create or modify feed month cloud-folder sources.

#### Scenario: Discover a thread before purchase
- **WHEN** a forum thread is discovered for a feed and month
- **THEN** the thread title and link are available in search tracking while the feed month's cloud-folder source remains unchanged

#### Scenario: Add a cloud-folder source after purchase
- **WHEN** an operator separately configures a supported cloud-folder link for a feed month
- **THEN** the existing feed source management and refresh behavior continues to use that cloud-folder link independently of forum search results
