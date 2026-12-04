# Spec Delta

## MODIFIED Requirements

### Requirement: Apply publication processing to extracted text
The system SHALL apply PDF cleanup, promotional classification, publication HTML generation, and safe HTML requirements to text produced by `pdf_oxide`. For PDFs whose filename matches `YYYY-MM-DD [skladchik.org].pdf`, publication processing SHALL omit a standalone `DD.MM.YYYY HH:MM` timestamp when it is leading publication metadata before the article title.

#### Scenario: Remove the leading СНМИ publication timestamp
- **WHEN** a PDF named `2026-12-04 [skladchik.org].pdf` begins with the standalone line `04.12.2026 12:12` before its article title
- **THEN** extracted text and published HTML omit that line and preserve the title and following article content

#### Scenario: Preserve date and time in article content
- **WHEN** a PDF named `2026-12-04 [skladchik.org].pdf` contains a date and time within its title or article body
- **THEN** the date and time remain in extracted text and published HTML

#### Scenario: Do not apply СНМИ timestamp cleanup to other filename forms
- **WHEN** a PDF filename does not match `YYYY-MM-DD [skladchik.org].pdf` and its content begins with a standalone date and time
- **THEN** publication processing preserves that line unless another applicable publication cleanup rule removes it

#### Scenario: Conversion encounters recognized publication chrome
- **WHEN** `pdf_oxide` extracts text from a PDF containing recognized boundary advertisements or Sponsr publication chrome
- **THEN** the applicable cleanup rules remove that content while preserving article content

#### Scenario: Converted content contains unsafe markup
- **WHEN** extracted text contains strings that resemble HTML or content that could form markup outside the permitted HTML policy
- **THEN** published HTML excludes unsafe elements and attributes

## ADDED Requirements

### Requirement: Normalize filename-derived display titles
The system SHALL omit the literal ` [skladchik.org]` suffix from titles derived from PDF filenames while preserving the filename's date prefix and the original stored filename.

#### Scenario: Display a Skladchik filename without the provider suffix
- **WHEN** a filename-derived title is generated from `2026-12-04 [skladchik.org].pdf`
- **THEN** the displayed title is `2026-12-04` and the stored filename remains unchanged

#### Scenario: Preserve article titles derived from PDF content
- **WHEN** a PDF has an article title extracted from its content
- **THEN** the article title remains the displayed title and is not replaced with a filename-derived title
