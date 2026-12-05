# Spec Delta

## MODIFIED Requirements

### Requirement: Remove trailing Sponsr navigation and promotion
The system SHALL omit recognized Sponsr navigation or promotional end matter that follows the article's ending, including all PDF content after the end-matter marker in reading order.

#### Scenario: News desk navigation follows the article ending
- **WHEN** the standalone “Пропуск на новостной деск” marker appears in the trailing end matter after the article body
- **THEN** the marker, its linked article teasers, and all subsequent page text and images are omitted from extracted text, published HTML, and Markdown

#### Scenario: Same-page image follows the navigation marker
- **WHEN** a recognized trailing news-desk navigation block has a positioned image after its marker on the same page
- **THEN** the image is omitted from published HTML and Markdown while article images before the marker remain

#### Scenario: Skladchik purchase promotion follows the article ending
- **WHEN** a trailing news-desk marker is followed by teaser cards and a Skladchik purchase promotion with a QR code
- **THEN** the marker, teasers, purchase promotion, QR code, and all later content are omitted from extracted text, published HTML, and Markdown

#### Scenario: Marker is absent or occurs before the article ending
- **WHEN** the standalone news desk marker is absent or article text continues after it
- **THEN** the system preserves the article content and does not truncate the PDF based on that marker

### Requirement: Apply publication processing to extracted text
The system SHALL apply PDF cleanup, promotional classification, publication HTML generation, and safe HTML requirements to text produced by `pdf_oxide`. For PDFs whose filename matches `YYYY-MM-DD [skladchik.org].pdf`, publication processing SHALL omit a standalone `DD.MM.YYYY HH:MM` timestamp when it is leading publication metadata before the article title, including when the timestamp is rendered as the first heading. The filename and RSS item title SHALL continue to use the filename date. Filename-derived fallback titles SHALL NOT be added to article content for these PDFs.

#### Scenario: Remove the leading СНМИ publication timestamp
- **WHEN** a PDF named `2026-12-04 [skladchik.org].pdf` begins with the standalone line `04.12.2026 12:12` before its article title
- **THEN** extracted text and published HTML omit that line and preserve the title and following article content

#### Scenario: Remove a timestamp rendered as the first heading
- **WHEN** a PDF named `2026-11-05 [skladchik.org].pdf` has `05.11.2026 12:12` rendered as the first heading before its article title
- **THEN** parsed text, published HTML, and Markdown omit the timestamp heading and preserve the article title, subtitle, and body

#### Scenario: Promote the article title after removing the timestamp heading
- **WHEN** removing the leading timestamp heading leaves the article title as the first `h3` heading in a date-named Skladchik PDF
- **THEN** publication processing renders that title as the top-level `h2` heading in HTML and Markdown, with subsequent section headings adjusted to remain below it; standalone bold section labels are rendered as `h3` headings

#### Scenario: Keep the filename date in the RSS title but out of fallback article content
- **WHEN** a PDF named `2026-11-05 [skladchik.org].pdf` has no recognized article title heading and its filename is used as the fallback title
- **THEN** the RSS item title remains `2026-11-05`, while article HTML and Markdown omit a filename-derived `2026-11-05` heading and begin with extracted article content

#### Scenario: Prefer an extracted article title over the filename date
- **WHEN** a date-named Skladchik PDF has a recognized article title in its extracted content
- **THEN** published article content uses that title and does not add the filename date as a second heading

#### Scenario: Preserve date and time in article content
- **WHEN** a PDF named `2026-12-04 [skladchik.org].pdf` contains a date and time within its title or article body
- **THEN** the date and time remain in extracted text and published HTML

#### Scenario: Do not apply СНМИ timestamp cleanup to other filename forms
- **WHEN** a PDF filename does not match `YYYY-MM-DD [skladchik.org].pdf` and its content begins with a standalone date and time
- **THEN** publication processing preserves that line unless another applicable publication cleanup rule removes it

#### Scenario: Preserve the filename date as the RSS item title
- **WHEN** an RSS item is generated for a PDF named `2026-12-04 [skladchik.org].pdf`
- **THEN** its filename and RSS item title remain `2026-12-04` while its article content omits a leading in-document publication timestamp

#### Scenario: Conversion encounters recognized publication chrome
- **WHEN** `pdf_oxide` extracts text from a PDF containing recognized boundary advertisements or Sponsr publication chrome
- **THEN** the applicable cleanup rules remove that content while preserving article content

#### Scenario: Converted content contains unsafe markup
- **WHEN** extracted text contains strings that resemble HTML or content that could form markup outside the permitted HTML policy
- **THEN** published HTML excludes unsafe elements and attributes
