# Spec Delta

## MODIFIED Requirements

### Requirement: Manage one forum search per feed and year
The protected operator dashboard SHALL provide a separate page to create and manage forum searches associated with existing feeds, with at most one search for each feed and year. The creation flow SHALL guide the operator through entering any valid year, selecting an available feed for that year, and entering a search term in that order.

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
- **WHEN** an operator enters any valid year, including a year with no configured cloud folders, and selects an existing available feed
- **THEN** the system allows the operator to continue creating the search for that feed and year

#### Scenario: Guide search setup in feed, year, term order
- **WHEN** an operator creates or edits a search
- **THEN** the interface presents year entry before feed selection and feed selection before search-term entry
- **AND** the available feed choices reflect the selected year and exclude feed/year pairs already tracked by another search
- **AND** when editing a search, its current feed remains available for its selected year

#### Scenario: Update or remove a search
- **WHEN** an operator changes or removes a saved search
- **THEN** the system preserves feed identity and existing feed year/month folder configuration

#### Scenario: Change search criteria
- **WHEN** an operator changes a saved search's term, year, or associated feed
- **THEN** the system clears its previously discovered thread matches and discovery outcome so they are not presented as results for the updated search

## ADDED Requirements

### Requirement: Present annual search results in a monthly table
The results view SHALL present all twelve calendar months for the selected search year as distinct table rows, including months without threads or configured cloud-folder sources.

#### Scenario: Show all calendar months
- **WHEN** an operator views results for a saved search
- **THEN** the table contains one row for each calendar month in the search year, including empty months

#### Scenario: Review monthly results and source status
- **WHEN** an operator reviews a month row
- **THEN** the row distinguishes discovered thread links from the cloud-folder linkage status and identifies when no thread was discovered or no cloud folder is linked

#### Scenario: Manage a manual thread URL from its month row
- **WHEN** an operator adds, updates, or removes a manual thread URL
- **THEN** the control is associated with that month and the manual URL remains distinct from automatically discovered thread links and cloud-folder sources

#### Scenario: Use the monthly table on a narrow screen
- **WHEN** an operator views the monthly results at a narrow viewport
- **THEN** all month data and controls remain reachable without causing horizontal overflow of the page
