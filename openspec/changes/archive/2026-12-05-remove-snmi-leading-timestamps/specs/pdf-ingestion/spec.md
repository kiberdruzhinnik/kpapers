# Spec Delta

## MODIFIED Requirements

### Requirement: Apply publication processing to extracted text
The system SHALL apply PDF cleanup, promotional classification, publication HTML generation, and safe HTML requirements to text produced by `pdf_oxide`. For PDFs whose filename matches `YYYY-MM-DD [skladchik.org].pdf`, publication processing SHALL omit a standalone `DD.MM.YYYY HH:MM` timestamp when it is leading publication metadata before the article title, including when the timestamp is rendered as the first heading. The filename and RSS item title SHALL continue to use the filename date.

#### Scenario: Remove the leading СНМИ publication timestamp
- **WHEN** a PDF named `2026-12-04 [skladchik.org].pdf` begins with the standalone line `04.12.2026 12:12` before its article title
- **THEN** extracted text and published HTML omit that line and preserve the title and following article content

#### Scenario: Remove a timestamp rendered as the first heading
- **WHEN** a PDF named `2026-11-05 [skladchik.org].pdf` has `05.11.2026 12:12` rendered as the first heading before its article title
- **THEN** parsed text, published HTML, and Markdown omit the timestamp heading and preserve the article title, subtitle, and body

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
