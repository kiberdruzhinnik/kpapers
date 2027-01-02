# Spec Delta

## MODIFIED Requirements

### Requirement: Omit Sponsr publication preamble
The system SHALL omit recognizable Sponsr publication chrome and article metadata that precede an identifiable article title or occur immediately after the title before the article body, so published content begins with the article title followed by the article body. The article body SHALL remain intact.

#### Scenario: Sponsr metadata precedes the article title
- **WHEN** a PDF contains a Sponsr masthead, author/byline, publication date/time, or reading duration before an identifiable article title
- **THEN** the preamble is omitted, the article title is the first published content, and the article body is preserved

#### Scenario: Remove the Sponsr date and reading duration shown in the publication header
- **WHEN** a Sponsr PDF contains `27 февр 11:44` and a reading duration before the headline `[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды, «бессмертные» портфели и стоицизм`
- **THEN** the published HTML begins with that headline as its first heading, omits both metadata values and the preceding Sponsr chrome, and preserves the content following the headline

#### Scenario: Sponsr PDF title is present in the filename but not the text layer
- **WHEN** the PDF's first extracted heading contains publication date/time and duration, its text layer omits the article title, and its filename contains the `[Философское]` headline
- **THEN** the filename headline is emitted as the first `<h2>`, the publication metadata is removed from extracted text, the article body remains, and XML-invalid control characters do not break RSS

#### Scenario: Remove date-only publication metadata and reading duration after a filename title
- **WHEN** the Sponsr PDF filename contains `[Философское] «Корпоративная скотина» — краткий учебник прикладного и финансового карьеризма _ CrimsonAlter – Analytics _ Sponsr`, followed by the standalone date `11 июля 2024` and reading duration `54 минуты` before the article text
- **THEN** published HTML begins with `<h2><strong>[Философское] «Корпоративная скотина» — краткий учебник прикладного и финансового карьеризма _ CrimsonAlter – Analytics _ Sponsr</strong></h2>`, omits the date and duration, and preserves the following article text

#### Scenario: Preserve a body paragraph that mentions a date and time
- **WHEN** a Sponsr article body has started and a body paragraph contains an ordinary date and time as part of its prose
- **THEN** the paragraph remains intact in extracted text and published HTML, while recognizable publication metadata at the preamble boundary is omitted

#### Scenario: No recognizable Sponsr preamble and title are present
- **WHEN** a PDF does not contain recognizable Sponsr publication chrome followed by an identifiable article title
- **THEN** leading text is preserved

### Requirement: Extract eligible PDFs with pdf_oxide default text extraction
The system SHALL use the `pdf_oxide` default text-line extraction path through the `pdfoxide` Go bindings for every eligible PDF, without OCR, and SHALL NOT switch to another extraction engine when conversion fails.

#### Scenario: Convert an eligible multi-page PDF
- **WHEN** an eligible PDF is refreshed
- **THEN** `pdfoxide` extracts each page with the `pdf_oxide` text-line extraction API and the page's available word and character layout data, preserving available text, run styling, and page reading order for the existing publication pipeline

#### Scenario: Conversion fails
- **WHEN** `pdf_oxide` cannot open or extract text from a PDF
- **THEN** the system records an ingestion error and preserves the last successfully processed content

#### Scenario: Scanned-only PDF has no extractable text
- **WHEN** a PDF contains only scanned pages and OCR is not enabled
- **THEN** the system reports extraction failure rather than publishing empty or incomplete output

#### Scenario: Recover text when the native glyph mapping is corrupted
- **WHEN** `pdf_oxide` returns U+FFFD, omits glyph text, or merges positioned words across a source-proven word space in an otherwise extractable PDF
- **THEN** the Go adapter SHALL consult a pinned pure-Go glyph decoder on the same PDF bytes, match recovered glyph text to the affected positioned words using page position and surrounding text, and repair only high-confidence mismatches before the existing Go publication pipeline
- **AND** the adapter SHALL preserve `pdf_oxide` as the primary source for page order, layout, image extraction, and rendering, and SHALL NOT use OCR or replace a missing URL solely from a link destination
- **AND** when the pure-Go decoder cannot decode a missing URL glyph and `pdf_oxide`'s Markdown extraction emits a URL destination that independently matches the page's positioned text fragments, the adapter SHALL use that destination as a last-resort recovery candidate; PDF link annotations are not required
- **AND** source-proven whitespace repair SHALL preserve the native text and punctuation sequence, skip ambiguous matches, and retain native word positions and style metadata

#### Scenario: Keep recovered numbers and URLs contiguous
- **WHEN** high-confidence source-backed glyph recovery restores missing characters within a numeric value such as `38,8%` or `+6,8%`, or within a URL
- **THEN** the recovered numeric value or URL remains complete and contiguous, without spaces inserted inside the token
- **AND** ambiguous characters remain unreconstructed and OCR is not used

## ADDED Requirements

### Requirement: Normalize spacing in uppercase ampersand initialisms
The system SHALL remove extraction-inserted whitespace between the ampersand and following uppercase letter in single-letter uppercase ampersand initialisms, consistently in extracted text, first-page text, HTML, and Markdown, while preserving other text and whitespace.

#### Scenario: Normalize spaces within uppercase ampersand initialisms
- **WHEN** extracted text contains `S& P`, `E& Y`, or `M& A` as uppercase ampersand initialisms
- **THEN** extracted text, first-page text, HTML, and Markdown contain `S&P`, `E&Y`, and `M&A` respectively, with other text and whitespace preserved
