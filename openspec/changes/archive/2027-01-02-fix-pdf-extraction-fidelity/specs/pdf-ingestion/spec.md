# Spec Delta

## ADDED Requirements

### Requirement: Preserve standalone PDF page artwork
The system SHALL preserve visible page artwork not returned by embedded-image or local vector-crop extraction when page text is empty or consists only of its matching printed page label, using a bounded full-page inline image. A page label alone SHALL NOT count as artwork.

#### Scenario: Page label accompanies standalone vector artwork
- **WHEN** a PDF page contains only its printed page number as extracted text and has visible vector artwork elsewhere on the page
- **THEN** the processed page includes a bounded full-page inline image that preserves the artwork

#### Scenario: Page contains only its printed page label
- **WHEN** a PDF page contains only its printed page number and has no other visible content
- **THEN** the processed page contains no full-page fallback image

### Requirement: Classify advertisements from explicit leading labels
Promotion classification SHALL recognize a leading `Реклама`, `Реклама:`, or `Реклама.` label on the first page, while a later ordinary prose mention of the bare word `реклама` SHALL NOT by itself classify the document as promotional.

#### Scenario: First page begins with an advertisement label
- **WHEN** the first page begins with `Реклама:` followed by promotional content
- **THEN** the document is classified as promotional

#### Scenario: Article body discusses advertising
- **WHEN** the first page has an article title and ordinary body prose that mentions `реклама`
- **THEN** the document is classified as a publication
