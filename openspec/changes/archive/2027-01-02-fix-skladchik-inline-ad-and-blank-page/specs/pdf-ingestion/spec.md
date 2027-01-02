# Spec Delta

## ADDED Requirements

### Requirement: Omit leading inline Skladchik purchase promotion
The system SHALL omit a leading inline Skladchik course-purchase promotional block at the start of PDF page 1 when it precedes an article title, together with an immediately following standalone publication timestamp line such as `01 янв 08:30`, from extracted text, published HTML, and Markdown. Article content mentioning `skladchik.org` outside this leading promotional block SHALL remain intact.

#### Scenario: Leading purchase block and timestamp precede the article title
- **WHEN** PDF page 1 starts with the lines `Этот курс приобретен честной совместной покупкой в Клубе «Складчик.org».`, `99% курсов и электронных книг, которые вы можете найти в интернете.`, `Приглашаем зарегистрироваться в Клубе по ссылке: https://sklad.ch/8tG7BCV`, and `чтобы получать обучающие курсы и электронные книги раньше всех.`, followed by `01 янв 08:30` and then the article title `Василий из колена Данова гордо побеждает Россию на рассвете жатвы`
- **THEN** the promotional lines and `01 янв 08:30` are omitted from extracted text, published HTML, and Markdown, and the published content begins with that article title as its `<h2>` heading followed by the article body

#### Scenario: Timestamp of a leading purchase block is a separate paragraph
- **WHEN** a PDF page 1 leading Skladchik purchase block is followed by a separate standalone `02 янв 08:30` line before the article title `Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана`
- **THEN** the purchase block and `02 янв 08:30` are omitted and the article title and its opening paragraph `Суббота, ув. друзья...` remain in order

#### Scenario: Non-leading or partial Skladchik mentions are preserved
- **WHEN** a PDF's page 1 starts with article prose that later mentions `skladchik.org` or `Честная совместная покупка`, or the leading text contains `skladchik.org` without the recognizable course-purchase promotional text
- **THEN** that text and its surrounding page content are preserved in extracted text, published HTML, and Markdown

## MODIFIED Requirements

### Requirement: Preserve standalone PDF page artwork
The system SHALL preserve visible page artwork not returned by embedded-image or local vector-crop extraction when page text is empty or consists only of its matching printed page label, using a bounded full-page inline image. A page label alone, or a thin hairline or border stroke confined to the outer page margin, SHALL NOT count as artwork.

#### Scenario: Page label accompanies standalone vector artwork
- **WHEN** a PDF page contains only its printed page number as extracted text and has visible vector artwork elsewhere on the page
- **THEN** the processed page includes a bounded full-page inline image that preserves the artwork

#### Scenario: Page contains only its printed page label
- **WHEN** a PDF page contains only its printed page number and has no other visible content
- **THEN** the processed page contains no full-page fallback image

#### Scenario: Textless separator page has only a page-edge hairline
- **WHEN** a PDF contains a textless separator page whose rendered non-background pixels lie only within the outer page margin, immediately followed by a recognized Skladchik promotional page that is removed
- **THEN** neither a full-page fallback image from the separator page nor any orphan trailing `<img>` appears in extracted HTML or Markdown, and the article ends with its final body paragraph

### Requirement: Omit Sponsr publication preamble
The system SHALL omit recognizable Sponsr publication chrome and article metadata that precede an identifiable article title or occur immediately after the title before the article body, so published content begins with the article title followed by the article body. The article body SHALL remain intact. A trailing provider tag `[skladchik.org]` in the filename SHALL NOT be interpreted as a Sponsr category headline.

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

#### Scenario: Provider suffix without a space is not a Sponsr title
- **WHEN** a PDF named `20270102 Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана[skladchik.org].pdf` has an extracted `<h2>` article title `Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана`
- **THEN** publication processing does not prepend a `[skladchik.org]` heading, keeps that extracted title as the first `<h2>` heading, and does not demote it to `<h3>`

### Requirement: Normalize filename-derived display titles
The system SHALL omit a trailing ` [skladchik.org]` or `[skladchik.org]` suffix (with or without a preceding space) from titles derived from PDF filenames while preserving the filename's date prefix and the original stored filename.

#### Scenario: Display a Skladchik filename without the provider suffix
- **WHEN** a filename-derived title is generated from `2026-12-04 [skladchik.org].pdf`
- **THEN** the displayed title is `2026-12-04` and the stored filename remains unchanged

#### Scenario: Preserve article titles derived from PDF content
- **WHEN** a PDF has an article title extracted from its content
- **THEN** the article title remains the displayed title and is not replaced with a filename-derived title

#### Scenario: Omit a space-less Skladchik provider suffix
- **WHEN** a filename-derived title is generated from `20270102 Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана[skladchik.org].pdf`
- **THEN** the displayed title ends with `дона Хуана` without `[skladchik.org]`, and the stored filename is unchanged
