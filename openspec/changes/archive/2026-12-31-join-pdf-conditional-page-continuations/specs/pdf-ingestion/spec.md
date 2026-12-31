# Spec Delta

## MODIFIED Requirements

### Requirement: Join wrapped lines within paragraphs
The system SHALL join line-wrapped text within a paragraph using spaces while preserving paragraph boundaries, including when a paragraph continues across adjacent PDF pages. A large vertical gap alone SHALL NOT split a sentence when the text and layout indicate that the next line continues it. The system SHALL treat an uppercase word or an opening quote as continuation evidence only when the preceding text is syntactically unfinished and the layout and styling are compatible; capitalization alone SHALL NOT establish a continuation. A sequence of capitalized name parts spanning a page boundary SHALL count as continuation evidence when the surrounding text forms an unfinished phrase and the layout and styling are compatible. A recognized prose abbreviation at the end of a line SHALL be treated as continuation evidence when the following text and compatible layout and styling indicate that the same sentence continues. An em dash at the start of a new page SHALL be treated as continuation evidence only when preceding text is syntactically unfinished and layout and styling are compatible. An ordinary sentence-ending period SHALL NOT by itself establish continuation.

#### Scenario: Prose wraps across extracted lines
- **WHEN** a paragraph is extracted as multiple lines separated by line breaks
- **THEN** those lines are joined into continuous prose with spaces and the paragraph remains a single HTML paragraph

#### Scenario: Separate paragraphs are extracted
- **WHEN** paragraphs are separated in the extracted text
- **THEN** each paragraph remains distinct in the resulting HTML

#### Scenario: A prose paragraph continues across a page boundary
- **WHEN** a page ends mid-sentence and the next page begins with its continuation
- **THEN** the text on both pages is joined with whitespace in one paragraph in extracted text and published HTML

#### Scenario: An uppercase phrase continues across a page boundary
- **WHEN** a page ends with `... посадить некоторых и напугать многих представителей группы` and the next page begins `Вэнса, Тиля, Маска и всех остальных «прагматиков».`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with whitespace and the phrase remains in one paragraph in extracted text and published HTML

#### Scenario: An uppercase word completes syntactically unfinished prose across a page boundary
- **WHEN** a page ends with `Конечно, на Балтике давненько не видали цунами. Конечно, бояться` and the next page begins `Фукусимы-на-Одере примерно то же, что бояться крокодилов в Енисее.`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with a space and the sentence remains in one paragraph in extracted text and published HTML

#### Scenario: An uppercase honorific continues a sentence across a page boundary
- **WHEN** a page ends with `... ибо если вы помогаете Его` and the next page begins `Превосходительству Генерал-Адмиралу Аладдину`, with compatible body-text styling and alignment
- **THEN** the boundary is joined with a space and the sentence remains in one paragraph in extracted text and published HTML

#### Scenario: An uppercase word closes a quoted phrase across a page boundary
- **WHEN** a page ends with `... «самое безопасное место для форсирования` and the next page begins `Мары» (спойлер — это участок на границе Кении и Танзании`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with a space and the quoted sentence remains in one paragraph in extracted text and published HTML

#### Scenario: An uppercase surname completes an unfinished phrase across a page boundary
- **WHEN** a page ends with `... в интернете наш король контента — не ежегодные послания покойного` and the next page begins `Баффетта акционерам и не уроки китайского`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with a space and the sentence remains in one paragraph in extracted text and published HTML

#### Scenario: An uppercase place name completes a modifier phrase across a page boundary
- **WHEN** a page ends with `...что в упомянутом ув. Петром` and the next page begins `Риме. Речь, естественно, об Акта Диурна`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with a space so `...что в упомянутом ув. Петром Риме.` remains in one paragraph in extracted text and published HTML


#### Scenario: A multi-part proper name continues across a page boundary
- **WHEN** a page ends with `... Гай Юлий Цезарь` and the next begins `Август Германик пришёл к власти`, with compatible body-text styling and alignment
- **THEN** the boundary is joined with a space and the sentence remains in one paragraph in extracted text and published HTML

#### Scenario: An uppercase paragraph follows a completed sentence at a page boundary
- **WHEN** a page ends with a complete sentence and the next page begins a separate paragraph with an uppercase word, without other continuation evidence
- **THEN** the page boundary remains a paragraph boundary in extracted text and published HTML

#### Scenario: An opening quote continues unfinished prose across a page boundary
- **WHEN** a page ends with `... есть два крупных` and the next page begins `«идеологических» течения в зависимости от того, какую стратегию они хотят реализовать в отношении`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with a space and the phrase remains in one paragraph in extracted text and published HTML

#### Scenario: A second quoted phrase continues across a page boundary
- **WHEN** a page ends with `... потому что в американском элитном (медийном, экспертном) сознании не могут одновременно` and the next page begins `«гореть» несколько тем. Всегда главные конфликты, «темки», бабки, привилегии, карьерные риски и карьерные`, with compatible body-text styling and alignment
- **THEN** the page boundary is joined with a space and the phrase remains in one paragraph in extracted text and published HTML

#### Scenario: A paragraph boundary falls at a page boundary
- **WHEN** the PDF layout indicates that the preceding paragraph ends and a new paragraph begins on the next page
- **THEN** the paragraphs remain distinct in extracted text and published HTML

#### Scenario: A sentence continues after a large vertical gap
- **WHEN** a line ends with continuation punctuation such as a comma and the following line begins as a grammatical continuation, with compatible text styling and alignment despite a large vertical gap
- **THEN** both lines remain in one paragraph in extracted text and published HTML

#### Scenario: A quoted phrase continues after a large vertical gap
- **WHEN** a line ends with `... есть два крупных` and the next line begins `«идеологических» течения в зависимости от того, какую стратегию они хотят реализовать в отношении`, with compatible body-text styling and alignment despite a large vertical gap
- **THEN** both lines remain in one paragraph in extracted text and published HTML, with a space before the opening quote

#### Scenario: A second quoted phrase continues after a large vertical gap
- **WHEN** a line ends with `... потому что в американском элитном (медийном, экспертном) сознании не могут одновременно` and the next line begins `«гореть» несколько тем. Всегда главные конфликты, «темки», бабки, привилегии, карьерные риски и карьерные`, with compatible body-text styling and alignment despite a large vertical gap
- **THEN** both lines remain in one paragraph in extracted text and published HTML, with a space before the opening quote

#### Scenario: A wrapped line continues after the honorific abbreviation
- **WHEN** a line ends with `ув.` and the following line begins with an uppercase continuation, as in `... экспресса» ув.` followed by `Александр Романов ...`, with compatible styling and alignment
- **THEN** both lines remain in one paragraph in extracted text and published HTML, even if a large vertical gap would otherwise suggest a paragraph boundary

#### Scenario: A wrapped line continues with the capitalized word after the honorific abbreviation
- **WHEN** a line ends with `ув.` and the following line begins `Собеседника.` as in `... стартового тезиса ув.` followed by `Собеседника. Идея ...`, with compatible styling and alignment
- **THEN** both lines remain in one paragraph in extracted text and published HTML

#### Scenario: A lowercase continuation follows an abbreviation across a page boundary
- **WHEN** a page ends with `Также почти 70% этих ув.` and the next page begins `россиян приобрели в среднем каждый по три игрули`, with compatible body-text styling and alignment
- **THEN** the text is joined as `Также почти 70% этих ув. россиян приобрели в среднем каждый по три игрули` in one paragraph in extracted text and published HTML

#### Scenario: A lowercase continuation follows another recognized prose abbreviation
- **WHEN** a line ends with a recognized prose abbreviation such as `т. д.` and the next line begins with lowercase text that continues the same sentence, with compatible styling and alignment
- **THEN** both lines remain in one paragraph in extracted text and published HTML

#### Scenario: An ordinary sentence-ending period does not imply continuation
- **WHEN** a line ends with a sentence-ending period that is not part of a recognized abbreviation and the PDF layout indicates a paragraph boundary before the next line
- **THEN** the paragraphs remain distinct in extracted text and published HTML

#### Scenario: A large gap marks a genuine paragraph boundary
- **WHEN** the PDF layout indicates that a large vertical gap separates complete prose paragraphs and no continuation evidence applies
- **THEN** the paragraphs remain distinct in extracted text and published HTML

#### Scenario: A lowercase sentence continuation follows a page-ending conjunction
- **WHEN** a page ends with `потому что` and the next page begins with `любой вопрос есть вопрос добра и зла`, as in the supplied PDF, with layout indicating the same paragraph
- **THEN** the extracted text and published HTML contain `потому что любой вопрос есть вопрос добра и зла` in one paragraph

#### Scenario: An em dash continues unfinished prose across a page boundary
- **WHEN** a page ends with `... Копить деньги и бриться` and the next page begins `— вещи в равной степени необходимые`, with compatible body-text styling and alignment
- **THEN** the em dash and following text continue the same sentence in one paragraph in extracted text and published HTML, with a space before the em dash

#### Scenario: An em dash begins a separate paragraph across a page boundary
- **WHEN** a page ends with a complete sentence and the next page begins a separate paragraph with an em dash, with layout indicating a paragraph break
- **THEN** the page boundary remains a paragraph boundary in extracted text and published HTML

#### Scenario: An uppercase subject continues a Russian conditional clause across pages
- **WHEN** a PDF page ends mid-sentence with the standalone conjunction `если` and the next page begins with its uppercase subject, as in `Гавана предпримет ответные меры.`, with compatible body-text styling and alignment
- **THEN** extracted text, published HTML, and exported Markdown preserve one paragraph across the boundary with whitespace between the words
