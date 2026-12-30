# Spec Delta

## ADDED Requirements

### Requirement: Join full-width page-ending lines with uppercase continuations
The system SHALL join text across a PDF page boundary when the preceding page's last line is not a heading, has no sentence-ending punctuation, ends with an alphabetic character, and extends close to the body text column's right edge, and the next page begins with an uppercase letter in compatible body-text size, style, and alignment. Without an established body text column right edge, this rule SHALL NOT apply.

#### Scenario: An uppercase geopolitical noun completes a noun phrase across a page boundary
- **WHEN** a page ends with a full-width unpunctuated line `... государствах, все их рано или поздно поглотило вечное проклятие` and the next page begins `Востока — вечная варварская угроза и вечный ответ на неё в виде рабства и деспотизма.`, with compatible body-text styling and alignment
- **THEN** extracted text, published HTML, and exported Markdown keep `... вечное проклятие Востока — ...` in one paragraph with a space across the page boundary

#### Scenario: An uppercase place name completes a bracketed phrase across a page boundary
- **WHEN** a page ends with a full-width unpunctuated line `... большинство в Сенате [через превращение]` and the next page begins `Вашингтона и Пуэрто-Рико в штаты ...`, with compatible body-text styling and alignment
- **THEN** extracted text, published HTML, and exported Markdown keep the phrase in one paragraph across the page boundary

#### Scenario: An uppercase subject follows a page-ending verb on a full line
- **WHEN** a page ends with a full-width unpunctuated line `... президентских выборов, о которых говорил` and the next page begins `Маск для того, чтобы ...`, with compatible body-text styling and alignment
- **THEN** extracted text, published HTML, and exported Markdown keep the sentence in one paragraph across the page boundary

#### Scenario: A short unpunctuated line does not establish continuation at a page boundary
- **WHEN** a page ends with a line that stops well short of the body column's right edge without sentence-ending punctuation, such as the list item `3. Ему нравился вкус колы`, and the next page begins a new paragraph `Даже в периоды экономических сложностей, ...` at the same left alignment
- **THEN** the page boundary remains a paragraph boundary in extracted text and published HTML

#### Scenario: A full unpunctuated line with incompatible layout or non-letter ending stays separate
- **WHEN** a page ends with an unpunctuated line that reaches the body column's right edge but the next page's uppercase text has a different left indentation, different body-text style or size, or the previous line ends with a digit or URL rather than a letter
- **THEN** the page boundary remains a paragraph boundary in extracted text and published HTML
