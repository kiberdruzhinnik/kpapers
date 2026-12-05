# Spec Delta

## ADDED Requirements

### Requirement: Remove trailing Sponsr navigation and promotion
The system SHALL omit recognized Sponsr navigation or promotional end matter that follows the article's ending, including all PDF content after the end-matter marker.

#### Scenario: News desk navigation follows the article ending
- **WHEN** the standalone “Пропуск на новостной деск” marker appears in the trailing end matter after the article body
- **THEN** the marker, its linked article teasers, and all subsequent page text and images are omitted from extracted text, published HTML, and Markdown

#### Scenario: Skladchik purchase promotion follows the article ending
- **WHEN** a Skladchik purchase promotion with its QR code follows the article's ending after a recognized trailing navigation marker
- **THEN** the promotion, QR code, and all other content after the marker are omitted from extracted text, published HTML, and Markdown

#### Scenario: Marker is absent or occurs before the article ending
- **WHEN** the standalone news desk marker is absent or article text continues after it
- **THEN** the system preserves the article content and does not truncate the PDF based on that marker
