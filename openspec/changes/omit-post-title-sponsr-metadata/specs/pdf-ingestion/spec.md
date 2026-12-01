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

#### Scenario: No recognizable Sponsr preamble and title are present
- **WHEN** a PDF does not contain recognizable Sponsr publication chrome followed by an identifiable article title
- **THEN** leading text is preserved
