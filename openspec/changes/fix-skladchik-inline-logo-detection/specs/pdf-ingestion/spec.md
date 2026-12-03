# Spec Delta

## MODIFIED Requirements

### Requirement: Omit recognizable inline Skladchik promotional logos
The system SHALL omit inline images that are recognizable as the Skladchik promotional logo from extracted PDF content. Other article images and rendered vector figures SHALL remain eligible for publication.

#### Scenario: Inline Skladchik logo interrupts article prose
- **WHEN** a wide inline image has the distinctive Skladchik banner appearance, with its orange wordmark and multicolor circular mark, regardless of whether its background is opaque or represented through transparency
- **THEN** the image is omitted from published HTML and Markdown while surrounding article text remains continuous

#### Scenario: Supplied Skladchik banner appears between article paragraphs
- **WHEN** the supplied PDF contains the wide `SKLADCHIK.ORG` banner with its multicolor circular mark between prose on page 11
- **THEN** the banner is omitted from published HTML and Markdown, and the text before and after it remains present in reading order

#### Scenario: Unrelated inline figure is retained
- **WHEN** a PDF contains an inline chart, photograph, or other image that does not match the Skladchik banner appearance
- **THEN** the image remains in published HTML and Markdown
