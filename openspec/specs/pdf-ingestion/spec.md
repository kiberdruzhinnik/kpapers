# pdf-ingestion Specification

## Purpose

Discovers eligible PDFs in supported public cloud folders, extracts and safely formats their text, and caches source and processed data for feed publication.

## Requirements

### Requirement: Discover only root-level PDFs
The system SHALL list only PDF files directly inside a configured month folder and SHALL NOT traverse subfolders.

#### Scenario: Folder contains a subfolder
- **WHEN** a refresh lists a month folder containing PDFs and a subfolder
- **THEN** only the direct PDF files are considered and the subfolder is ignored

#### Scenario: Folder contains non-PDF files
- **WHEN** a refresh lists a direct child that is not a PDF
- **THEN** the child is not ingested as a feed entry

### Requirement: Extract and sanitize PDF text
The system SHALL extract available text from each eligible PDF and expose it only as HTML composed of an allowlist of basic structural and emphasis tags without executable content or unsafe attributes.

#### Scenario: Text PDF is processed
- **WHEN** an eligible PDF contains extractable text
- **THEN** the system produces readable HTML using only the configured safe tag allowlist

#### Scenario: PDF has no extractable text
- **WHEN** text extraction yields no usable text or fails
- **THEN** the system records an ingestion error and does not publish an empty or unsafe entry

### Requirement: Cache source and processed PDF data
The system SHALL cache each discovered file's provider metadata, source content fingerprint, extraction pipeline revision, extracted text, and sanitized HTML for reuse between refreshes. Cached extraction SHALL be reused only when both the source fingerprint and extraction pipeline revision match, unless an operator forces parsing.

#### Scenario: Source file is unchanged
- **WHEN** a scheduled refresh sees the same source fingerprint and extraction pipeline revision as the cached version
- **THEN** the system reuses the cached extraction without downloading and parsing the PDF again

#### Scenario: Source file changes
- **WHEN** a refresh detects a changed source fingerprint
- **THEN** the system downloads and processes the changed PDF and updates its cached version

#### Scenario: Extraction pipeline changes for an unchanged PDF
- **WHEN** a refresh sees an unchanged source fingerprint but a newer extraction pipeline revision
- **THEN** the system downloads and processes the PDF again and updates its cached extracted text and sanitized HTML

#### Scenario: Operator forces parsing of an unchanged PDF
- **WHEN** an operator forces parsing for a PDF whose source fingerprint has not changed
- **THEN** the system bypasses cached extraction, processes the PDF, and replaces the cached extracted text and sanitized HTML after successful processing

### Requirement: Validate provider PDF download destinations
Before fetching a discovered PDF, the system SHALL require an HTTPS download URL whose resolved destination addresses are public, and SHALL reject private or otherwise non-public network destinations without making the request. The same policy SHALL apply to every redirect destination.

#### Scenario: PDF download uses a public HTTPS host outside the provider's usual domains
- **WHEN** a provider returns an HTTPS download URL on a public network host
- **THEN** the system may request that destination subject to the existing timeout, response-size, and redirect controls

#### Scenario: Yandex Disk returns an allowed download destination
- **WHEN** a Yandex Disk PDF is fetched from an HTTPS destination that resolves to public addresses
- **THEN** the system may request that destination subject to the existing timeout, response-size, and redirect controls

#### Scenario: Yandex Disk returns a destination outside its allowlist
- **WHEN** a Yandex Disk PDF download URL uses a public HTTPS host outside the former provider allowlist
- **THEN** the system may request that destination subject to the same public-address, timeout, response-size, and redirect controls

#### Scenario: Mail Cloud returns an allowed download destination
- **WHEN** a Mail Cloud PDF is fetched from an HTTPS destination that resolves to public addresses
- **THEN** the system may request that destination subject to the existing timeout, response-size, and redirect controls

#### Scenario: Mail Cloud returns a destination outside its allowlist
- **WHEN** a Mail Cloud PDF download URL uses a public HTTPS host outside the former provider allowlist
- **THEN** the system may request that destination subject to the same public-address, timeout, response-size, and redirect controls

#### Scenario: Download URL resolves to a private or otherwise non-public address
- **WHEN** a provider returns an HTTPS download URL whose destination resolves to a private or otherwise non-public address
- **THEN** the system rejects the URL before connecting and records the document extraction as failed

#### Scenario: Redirect targets a private or otherwise non-public address
- **WHEN** a download redirects to a destination that resolves to a private or otherwise non-public address
- **THEN** the system stops the redirect and records the document extraction as failed

#### Scenario: Download destination uses a non-HTTPS scheme
- **WHEN** a provider returns a PDF download URL that does not use HTTPS
- **THEN** the system rejects the URL before making the download request and records the extraction as failed

#### Scenario: Download destination is rejected during refresh
- **WHEN** a provider returns an invalid PDF download destination for a document with previously cached content
- **THEN** the system records the refresh failure and retains the last successfully processed cached entry

### Requirement: Preserve cached entries on refresh failure
The system SHALL retain the last successfully processed version of an entry when a later provider request or extraction attempt fails.

#### Scenario: Provider is unavailable
- **WHEN** a refresh cannot list or download a source file
- **THEN** the system keeps the last successful cached entry and records the refresh failure

### Requirement: Remove a recognized boundary-page advertisement
The system SHALL omit a dedicated Skladchik promotional page from extracted text, published HTML, Markdown, and inline images when it appears as the first or final PDF page, even if extraction places that page's content within the article flow. Recognition SHALL support both the Club advertisement and the “куплено на skladchik.ORG” advertisement.

#### Scenario: PDF begins with the purchased-on Skladchik advertisement
- **WHEN** the first page begins with “куплено на” and contains `skladchik.ORG` as the advertisement's destination
- **THEN** the first page is excluded from extracted text and published HTML

#### Scenario: PDF ends with the Skladchik Club advertisement
- **WHEN** the final page contains the `skladchik.ORG`, “Ты еще не в Клубе?”, and “Что такое Клуб «Складчик»?” promotional text
- **THEN** the final page is excluded from the extracted text and published HTML

#### Scenario: Final-page advertisement content is extracted in the middle of the article
- **WHEN** a dedicated final Skladchik promotional page is represented in extracted text or images between article pages
- **THEN** all text and images from that promotional page are omitted while article text and unrelated article images remain in reading order

#### Scenario: A boundary page contains ordinary article text
- **WHEN** a first or final page mentions `skladchik.ORG` without matching either recognized advertisement pattern
- **THEN** the page remains in extracted text and published HTML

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

#### Scenario: Preserve a body paragraph that mentions a date and time
- **WHEN** a Sponsr article body has started and a body paragraph contains an ordinary date and time as part of its prose
- **THEN** the paragraph remains intact in extracted text and published HTML, while recognizable publication metadata at the preamble boundary is omitted

#### Scenario: No recognizable Sponsr preamble and title are present
- **WHEN** a PDF does not contain recognizable Sponsr publication chrome followed by an identifiable article title
- **THEN** leading text is preserved

#### Scenario: Provider suffix without a space is not a Sponsr title
- **WHEN** a PDF named `20270102 Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана[skladchik.org].pdf` has an extracted `<h2>` article title `Христиане разных версий выбирают между бомбой для Ирана и серебряной пулей для дона Хуана`
- **THEN** publication processing does not prepend a `[skladchik.org]` heading, keeps that extracted title as the first `<h2>` heading, and does not demote it to `<h3>`

### Requirement: Omit page labels from extracted text
The system SHALL omit standalone numeric page labels that match each content page's one-based position after recognized promotional pages are removed, regardless of where the label appears in the extracted line order. Numbers that are part of content or do not match the content-page position SHALL be preserved.

#### Scenario: Page starts with its printed page number
- **WHEN** the first non-empty extracted line of a page is only that page's printed number in the document's sequence
- **THEN** the number is omitted from extracted text

#### Scenario: Page number follows extracted page content
- **WHEN** a standalone line containing only that page's printed number appears after other extracted lines on that page
- **THEN** the number is omitted from extracted text and published HTML

#### Scenario: A misplaced promotional page does not shift content-page numbering
- **WHEN** a recognized promotional page appears between extracted article pages and subsequent pages contain standalone labels matching their one-based content-page positions
- **THEN** the promotional page and matching page labels are omitted from extracted text and published HTML

#### Scenario: Leading advertisement page shifts printed numbering
- **WHEN** a PDF begins with a boundary advertisement page that is removed and the first remaining content page prints `1`
- **THEN** that `1` and later matching standalone page numbers are omitted from extracted text and published HTML

#### Scenario: A number appears in page content
- **WHEN** a number appears as part of a line with other content or does not match the document's printed page-number sequence
- **THEN** the number is preserved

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

### Requirement: Join parenthetical continuations across page boundaries
The system SHALL keep a prose paragraph continuous across a PDF page boundary when the text continues an open parenthetical and the text and layout indicate that it continues the preceding paragraph, even when the continuation begins with an uppercase word.

#### Scenario: Page continuation begins with a parenthetical phrase
- **WHEN** a page ends mid-sentence and the next page begins with an opening parenthesis followed by lowercase prose, with compatible styling and alignment
- **THEN** both pages' text is joined with whitespace in one paragraph in extracted text and published HTML

#### Scenario: An open parenthetical continues with an uppercase word across a page boundary
- **WHEN** a page ends with `... в адрес Пекина (Москвы,` and the next page begins `Тегерана и т. д., причём нужно ещё понимать...`, with compatible styling and alignment
- **THEN** both pages' text is joined with whitespace in one paragraph in extracted text and published HTML, preserving the parenthetical phrase

#### Scenario: Parenthetical continuation follows a completed sentence
- **WHEN** a page ends with a completed sentence and the next page begins a parenthetical phrase as a new paragraph
- **THEN** the paragraphs remain distinct in extracted text and published HTML

### Requirement: Render PDF headings with semantic levels
The system SHALL identify document titles and section headings from corroborating PDF typography and layout cues and render them using `<h2>` for document titles, `<h3>` for top-level sections, and bold text for deeper headings. It SHALL NOT emit `<h1>`, `<h4>`, or deeper heading tags.

#### Scenario: Render document title and supported section hierarchy
- **WHEN** a PDF contains a document title and visually distinct section and subsection headings supported by typography and layout cues
- **THEN** the title is rendered as `<h2>`, top-level sections as `<h3>`, and deeper headings as bold text in a paragraph using `<b>`

#### Scenario: Never emit banned heading tags
- **WHEN** extracted PDF content is rendered as article HTML
- **THEN** the HTML contains no `<h1>`, `<h4>`, or deeper heading tags

### Requirement: Preserve title and lead as distinct content blocks
The system SHALL preserve a visually distinct document title and introductory lead as separate semantic blocks in extracted HTML, followed by body content in its own paragraphs.

#### Scenario: PDF title is followed by an introductory lead
- **WHEN** a PDF presents a visually distinct title followed by an introductory paragraph and body paragraphs
- **THEN** extracted HTML represents the title as `<h2>`, the introductory paragraph, and the body paragraphs as distinct elements in the same reading order

#### Scenario: Title wraps across visual lines
- **WHEN** a document title spans multiple visual lines before an introductory paragraph
- **THEN** the title lines are combined into one `<h2>` element and the introductory paragraph remains a separate element

#### Scenario: Long CrimsonAnalytics headline wraps across visual lines
- **WHEN** a CrimsonAnalytics headline longer than 160 characters spans multiple visual lines before an introductory paragraph
- **THEN** the joined headline is emitted as one `<h2>`, and the introductory paragraph remains a separate element

#### Scenario: Supplied CrimsonAnalytics headline is reconstructed as one heading
- **WHEN** the supplied headline begins `[Новостной деск] Последствия ударов по Крымскому мосту` and continues across visual lines through `возобновления «горячей» войны с Ираном`
- **THEN** the complete title `[Новостной деск] Последствия ударов по Крымскому мосту, контуры «плана Кушнера» по продаже «украинского будущего» лондонским покровителям Зеленского и пять причин в пользу возобновления «горячей» войны с Ираном` is emitted once as one `<h2>`, with the lead remaining a separate element

### Requirement: Preserve the complete wrapped CrimsonAnalytics headline
The system SHALL combine the visual lines of a supplied CrimsonAnalytics headline into one `<h2>`, prefer that complete headline over a shorter filename preview that repeats its beginning, omit publication date/time and reading-duration metadata between the preview and complete headline, and keep the following literal Markdown disclaimer in its own bold paragraph.

#### Scenario: Parse the supplied Coffee with a Banker headline and disclaimer
- **WHEN** the PDF contains the headline beginning `[Кофе с банкиром] Последствия поражения Трампа` and ending `заработках на деклассированных элементах и спонсорах Демпартии.` across wrapped lines, followed by `**это не инвестиционные рекомендации**`
- **THEN** published HTML begins with the complete headline in one `<h2>`, followed by `<p><strong>**это не инвестиционные рекомендации**</strong></p>`

#### Scenario: Reconstruct the supplied Novostnoy Desk headline
- **WHEN** the PDF headline begins `[Новостной деск] Новый импичмент Трампу` and continues on visually continuous lines through `гражданской войны внутри американской силовой элиты`
- **THEN** published HTML begins with the complete headline `[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты` in one `<h2>`, followed by the disclaimer in its own bold paragraph

#### Scenario: Prefer the full Russian List headline over its filename preview
- **WHEN** the PDF filename preview is `[Новостной деск] Апдейты по бумагам «Русского списка»` and the article headline continues with `: акции, коммерческая недвига, золото… Плюс: последствия выборов в США, отставка Лагард, уход главного защитника российских ЗВР, а также «ГУЛАГ-202» и прочие интересности с неприятностями`
- **THEN** published HTML begins with the complete expanded headline in one `<h2>` and does not emit the shorter preview as a separate heading

#### Scenario: Prefer the full Crimean Bridge headline over its filename preview
- **WHEN** the PDF filename preview is `[Новостной деск] Последствия ударов по Крымскому мосту` and the article headline continues with `, контуры «плана Кушнера» по продаже «украинского будущего» лондонским покровителям Зеленского и пять причин в пользу возобновления «горячей» войны с Ираном`
- **THEN** published HTML begins with the complete expanded headline in one `<h2>` and does not emit the shorter preview as a separate heading

#### Scenario: Omit metadata between the Coffee with a Banker preview and full headline
- **WHEN** the PDF contains the short preview `[Кофе с банкиром] Последствия поражения Трампа`, followed by publication time `11 нояб 0:33`, reading duration `1 минута`, and the expanded headline
- **THEN** published HTML begins with only the expanded headline in one `<h2>` and omits the preview, timestamp, and reading duration from the leading publication content

#### Scenario: Preserve the article when no expanded headline follows a preview
- **WHEN** a PDF contains a filename preview but no following headline that clearly extends that preview
- **THEN** the preview and subsequent article content remain available without unrelated leading content being removed

### Requirement: Keep ordinary prose as paragraph content
Font size or spacing alone SHALL NOT cause ordinary prose to be classified as a heading. A lowercase line that continues unfinished prose SHALL remain in the same paragraph when layout and typography are compatible, even if extracted styling makes the continuation resemble a heading. Across adjacent pages, an unfinished sentence followed by an uppercase phrase in opening quotation marks SHALL remain continuous when layout and styling are compatible. Text that would otherwise be classified below `<h3>` SHALL remain paragraph content formatted with `<b>` only when corroborating typography and layout identify it as a deeper heading.

#### Scenario: Preserve ordinary prose as paragraphs
- **WHEN** extracted text is ordinary body prose rather than a heading
- **THEN** it remains rendered as paragraph content and is not promoted to a heading

#### Scenario: Keep visually prominent prose as paragraphs
- **WHEN** a body paragraph is larger or more widely spaced than surrounding text but has no corroborating heading cues
- **THEN** the paragraph remains in a `<p>` element and is not promoted to `<h3>` or bold heading text

#### Scenario: Keep lower-level heading candidates as paragraphs
- **WHEN** typography and layout identify a line as a heading deeper than the supported `<h3>` level
- **THEN** its text is rendered in a `<p><b>...</b></p>` element and no `<h4>` or deeper heading element is emitted

#### Scenario: Keep Sponsr body blocks distinct after a recovered filename headline
- **WHEN** a Sponsr PDF has an image-only `[Философское]` headline recovered from its filename, followed by a bold disclaimer, ordinary paragraphs, an indented notice, and more article text
- **THEN** the headline is the first `<h2>`, the disclaimer remains a paragraph with `<strong>`, ordinary text remains in `<p>` elements, the notice is grouped in one `<blockquote>`, and body text is not promoted to `<h3>` or bold heading text based on font size alone

#### Scenario: Keep a lowercase prose continuation with its paragraph
- **WHEN** a body line ends mid-sentence and the next lowercase line has compatible size, alignment, and styling, but heading heuristics would otherwise classify that next line as a heading
- **THEN** both lines remain in the same paragraph, and heading formatting does not add bold to the continuation

#### Scenario: Preserve the supplied France24 paragraph as ordinary prose
- **WHEN** the paragraph contains `... занятный призыв двух` followed on the next visual line by `прокиевских европейских руководителей к Киеву. Согласно France24:`
- **THEN** the text is rendered continuously in one normal paragraph, with no paragraph break or heading-induced bold around the continuation

#### Scenario: Join an uppercase quoted continuation across pages
- **WHEN** a page ends with `Автор имеет погоняло` and the next page begins with the compatible bold run `«Сверчок»` continuing that sentence
- **THEN** extracted text and published HTML keep the sentence continuous across the page boundary and preserve the source bold styling without introducing a paragraph break

### Requirement: Combine wrapped heading lines
Visual continuation lines of one logical heading SHALL be combined with whitespace between words, including when emphasis changes between adjacent lines, when typography and layout support treating them as one heading. The source emphasis SHALL remain represented within the combined heading.

#### Scenario: Keep a wrapped document title as one heading
- **WHEN** the document title wraps across multiple PDF lines but remains one logical title
- **THEN** all title text is rendered in one `<h2>` with spaces between the wrapped lines, not split into separate heading levels

#### Scenario: Keep a wrapped section headline as one heading
- **WHEN** a top-level headline wraps across multiple PDF lines but remains one logical heading
- **THEN** all heading text is rendered in one `<h3>` with spaces between the wrapped lines

#### Scenario: Preserve a title that changes emphasis across wrapped lines
- **WHEN** a title line is followed by a visually continuous title line that differs only in bold or italic emphasis, as in “Рухнувшие империи объясняют, зачем нужен” followed by bold “Трамп”
- **THEN** the complete title is rendered as one `<h2>`, preserving the emphasis on “Трамп”, and the following lead remains a separate paragraph

### Requirement: Preserve bold and italic PDF styling
The system SHALL represent bold text with `<strong>` and italic text with `<em>`, including both tags when a text run has both styles, while leaving normally styled text unwrapped. Adjacent text runs with the same style SHALL be merged into continuous semantic tags within a paragraph or heading, including when separated only by a whitespace run; spaces and actual block boundaries SHALL be preserved. For the literal investment disclaimer `**это не инвестиционные рекомендации**`, the marker characters SHALL remain visible inside its generated `<strong>` element.

#### Scenario: Render bold and italic runs
- **WHEN** a PDF text run uses bold or italic styling
- **THEN** the corresponding text is wrapped in `<strong>` or `<em>` in the resulting HTML

#### Scenario: Render text with both styles
- **WHEN** a PDF text run uses both bold and italic styling
- **THEN** the resulting HTML nests `<strong>` and `<em>` around that text

#### Scenario: Preserve normal text
- **WHEN** a PDF text run has neither bold nor italic styling
- **THEN** the resulting HTML does not add emphasis tags around it

#### Scenario: Merge adjacent runs with the same style
- **WHEN** consecutive runs within one paragraph use the same italic style
- **THEN** their text is rendered inside one continuous `<em>` element with intervening spaces preserved

#### Scenario: Merge same-style runs inside a heading
- **WHEN** date and time text inside one heading are emitted as adjacent bold runs separated only by whitespace
- **THEN** both values are rendered inside one `<strong>` element with one space between them

#### Scenario: Preserve nested style changes and paragraph boundaries
- **WHEN** a bold run appears inside an italic paragraph and the document has a paragraph break before the next italic text
- **THEN** bold is nested inside the continuous italic span, and the next paragraph remains a separate paragraph

#### Scenario: Interpret Markdown bold markers in extracted PDF text
- **WHEN** extracted text contains a matched Markdown bold span other than the literal investment disclaimer `**это не инвестиционные рекомендации**`
- **THEN** the marker characters are removed and the enclosed text is emitted inside `<strong>` tags, combined with any PDF font styling without duplicate or fragmented emphasis tags

#### Scenario: Preserve literal markers in the investment disclaimer
- **WHEN** extracted text contains the literal investment disclaimer `**это не инвестиционные рекомендации**`
- **THEN** the full literal span, including both pairs of asterisks, is emitted inside `<strong>` tags without duplicate or fragmented emphasis tags

#### Scenario: Preserve unmatched Markdown marker characters
- **WHEN** extracted text contains unmatched `**` marker characters
- **THEN** the unmatched characters remain ordinary escaped text and do not cause the surrounding content to be dropped or incorrectly emphasized

#### Scenario: Keep an explicit bold disclaimer in a paragraph
- **WHEN** a PDF contains the literal disclaimer `**это не инвестиционные рекомендации**` after its title
- **THEN** it is rendered as `<p><strong>**это не инвестиционные рекомендации**</strong></p>`, not as a heading, with the marker characters preserved

#### Scenario: Preserve a bold word within regular prose
- **WHEN** a PDF paragraph contains a word set in bold between normally styled words
- **THEN** the word is emitted inside `<strong>` while surrounding text remains unwrapped and in the original reading order


### Requirement: Preserve fill-and-stroke PDF emphasis on non-bold font faces
When a PDF paints text using a fill-and-stroke text rendering mode (Tr 2 or 6) on a font face whose metadata is not bold, the system SHALL treat that stroked run as bold emphasis even though font metadata alone leaves it regular. Stroked runs SHALL be emitted inside `<strong>` (and corresponding bold Markdown), merged with adjacent runs of the same bold state and leaving surrounding regular text unwrapped. Invisible text rendering modes (Tr 3 and 7) SHALL remain excluded.

#### Scenario: Inline fill-and-stroke bold phrase within regular prose
- **WHEN** a PDF paragraph mixes non-stroked regular runs with fill-and-stroke runs on the same non-bold font face, as `А как я могу сравнивать` followed by stroked `свой нынешний труд с собственным трудом 30-`
- **THEN** published HTML wraps only the stroked phrase in `<strong>` and leaves `А как я могу сравнивать` unwrapped

#### Scenario: Fill-and-stroke bold phrase in a numbered paragraph
- **WHEN** a PDF numbered paragraph begins with `1) ` in non-stroked mode followed by a fill-and-stroke span `что такое материя-то — мы уж точно познали` on the same light font face and then non-stroked regular prose
- **THEN** published HTML and Markdown preserve `что такое материя-то — мы уж точно познали` inside `<strong>` / `**...**` and keep the `1) ` label and remainder of the paragraph regular

#### Scenario: Font-metadata bold continues to be preserved without duplication
- **WHEN** a text run already carries bold font metadata and is also painted with a fill-and-stroke rendering mode
- **THEN** the run is rendered with a single `<strong>` element and adjacent runs with identical style are merged without duplicate nested tags

### Requirement: Render visually indented notice regions as blockquotes
The system SHALL identify a notice heading such as “Традиционные технические предуведомления:” and its visually indented continuation region from PDF text position and layout relative to the ordinary body text on the same page. It SHALL wrap that region in a `<blockquote>`, preserve the heading and paragraph boundaries inside it, and end the blockquote when the text returns to the ordinary body margin. It SHALL preserve ordinary body text outside the indented region. Unrelated content on another page SHALL NOT change the body margin used to classify blockquotes.

#### Scenario: Render the technical notice and its indented contents as a blockquote
- **WHEN** “Традиционные технические предуведомления:” begins a visually indented region followed by notice paragraphs
- **THEN** the heading and indented notice paragraphs are contained in one `<blockquote>` with their paragraph and inline emphasis markup preserved

#### Scenario: End a blockquote when ordinary body text resumes
- **WHEN** text following an indented notice region returns to the ordinary body margin
- **THEN** the `<blockquote>` ends before that text, which remains outside the blockquote as ordinary document content

#### Scenario: Ordinary article text follows a left-aligned promotional footer
- **WHEN** a PDF contains article body text and a separate promotional footer positioned farther left than the body text on another page
- **THEN** the article body remains ordinary paragraph content and is not wrapped in blockquote markup

### Requirement: Omit standalone Sponsr branding from extracted PDF content
The system SHALL omit the standalone branding line `Кримсон Аналитика – CrimsonAnalytics` from extracted text and published HTML wherever it appears as publication chrome in a PDF.

#### Scenario: Branding appears as its own line on a later page
- **WHEN** an eligible PDF contains the branding line as a standalone line on any page, including after the first page
- **THEN** the line is absent from cached extracted text and published HTML while surrounding article content is preserved

#### Scenario: Branding is part of an article sentence
- **WHEN** an eligible PDF mentions the same branding text as part of a larger article sentence or paragraph
- **THEN** the article text is preserved in extracted text and published HTML

### Requirement: Omit trailing Sponsr navigation after the investment disclaimer
For a Sponsr article PDF with the recognizable investment disclaimer near its end, the system SHALL preserve the complete disclaimer block and omit subsequent series navigation and related-content material from extracted text and published HTML.

#### Scenario: Trailing series label and related article follow the disclaimer
- **WHEN** a Sponsr PDF contains the investment disclaimer followed by a series label, navigation controls, or a related-article teaser
- **THEN** the complete disclaimer remains in extracted text and published HTML, and the subsequent navigation and related-content material is omitted

#### Scenario: Related article continues onto another page
- **WHEN** a related-article teaser begins after the investment disclaimer and its title or date continues onto a following page
- **THEN** the teaser content is omitted across the page boundary while the disclaimer and all preceding article content remain

#### Scenario: No recognizable investment disclaimer is present
- **WHEN** a PDF has no recognizable investment disclaimer near its end
- **THEN** trailing text is preserved and this cleanup does not remove content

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

### Requirement: Reprocess content when the effective engine changes
The system SHALL include the effective extraction engine and processing revision in cache identity and reprocess affected documents on their next refresh, even if their source fingerprint is unchanged.

#### Scenario: Feed changes engines
- **WHEN** a cached document is refreshed after its effective engine changes
- **THEN** the system extracts it with the newly selected engine instead of reusing the previous engine's cache

#### Scenario: Extraction fails
- **WHEN** the selected engine fails or is unavailable
- **THEN** the system records the failure and continues publishing the last successfully processed content without silently switching engines

#### Scenario: Cached content is reused after a failed refresh
- **WHEN** a later refresh reuses a matching successful cache after an extraction failure
- **THEN** the cached entry remains available in RSS and the document's recovery state reflects the successful reuse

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

### Requirement: Classify advertisements from explicit leading labels
Promotion classification SHALL recognize a leading `Реклама`, `Реклама:`, or `Реклама.` label on the first page, while a later ordinary prose mention of the bare word `реклама` SHALL NOT by itself classify the document as promotional.

#### Scenario: First page begins with an advertisement label
- **WHEN** the first page begins with `Реклама:` followed by promotional content
- **THEN** the document is classified as promotional

#### Scenario: Article body discusses advertising
- **WHEN** the first page has an article title and ordinary body prose that mentions `реклама`
- **THEN** the document is classified as a publication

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

### Requirement: Reprocess content when the processing pipeline changes
The system SHALL include the `pdf_oxide` engine identity and processing revision in cache identity and reprocess affected documents on their next refresh when the processing revision changes, even if their source fingerprint is unchanged.

#### Scenario: Processing revision changes
- **WHEN** a cached document is refreshed after the PDF processing revision changes
- **THEN** the system converts it with `pdf_oxide` instead of reusing content produced by an earlier pipeline revision

#### Scenario: Conversion fails
- **WHEN** `pdf_oxide` fails or is unavailable
- **THEN** the system records the failure and continues publishing the last successfully processed content without silently switching engines

#### Scenario: Cached content is reused after a failed refresh
- **WHEN** a later refresh reuses a matching successful cache after a conversion failure
- **THEN** the cached entry remains available in RSS and the document's recovery state reflects the successful reuse

### Requirement: Preserve spacing and punctuation between extracted PDF words
The system SHALL reconstruct readable text from extracted PDF words without inserting spaces that split compounds or separate punctuation from adjacent text. It SHALL remove a discretionary line-ending hyphen when joining a lowercase continuation on the next visual line, while preserving spaces between distinct words.

#### Scenario: Preserve hyphenated compounds
- **WHEN** extracted PDF words form a hyphenated compound such as `поп-психологии`, `по-идиотски`, or `культурно-техническом`
- **THEN** extracted text and published HTML contain the compound without spaces around its hyphen

#### Scenario: Preserve a compound split at a visual line break
- **WHEN** a visual line break separates a hyphenated word into a line ending such as `по-`, `чем-`, or `объяснения-` and a lowercase continuation such as `товарищески`, `нибудь`, or `мастерключа`
- **THEN** extracted text and published HTML join each word without a space after its hyphen, as `по-товарищески`, `чем-нибудь`, and `объяснения-мастерключа`

#### Scenario: Remove a discretionary line-ending hyphen
- **WHEN** a visual line ends with `пристрасти-` or `неискушен-` and the next line begins with `лись` or `ными`
- **THEN** extracted text and published HTML join the fragments as `пристрастились` and `неискушенными`, without a hyphen or space

#### Scenario: Keep punctuation attached to adjacent text
- **WHEN** extracted PDF words include punctuation such as a comma or closing guillemet
- **THEN** extracted text and published HTML contain no space before that punctuation

#### Scenario: Preserve spaces between distinct words
- **WHEN** extracted PDF words are separated as distinct prose words
- **THEN** extracted text and published HTML include the required inter-word spaces

#### Scenario: Preserve italic styling while reconstructing spacing
- **WHEN** a compound, punctuation mark, or closing guillemet spans differently styled extracted words
- **THEN** text spacing and punctuation remain correct and the applicable emphasis markup is preserved

### Requirement: Preserve conventional prose word spacing
The system SHALL preserve conventional spaces at prose word boundaries when reconstructing PDF text, even when the measured word gap is narrow or absent.

#### Scenario: Parenthesis follows a word in prose
- **WHEN** extracted prose contains a word immediately followed by an opening parenthesis in the PDF word sequence
- **THEN** the reconstructed text separates them with a space, as in `элите (если`, `раз (с точки зрения её авторов) находилась`, and `в сутки (б/с)`

#### Scenario: Parenthesis follows a conjunction in prose
- **WHEN** extracted prose contains a conjunction immediately followed by an opening parenthesis in the PDF word sequence
- **THEN** the reconstructed text separates them with a space, as in `руководства и (возможно)` and `должен был (и мог бы)`

#### Scenario: Parenthesis follows an acronym or phrase in prose
- **WHEN** extracted prose has a parenthetical acronym or explanation immediately after a word
- **THEN** the reconstructed text separates them with a space, as in `Ирана (КСИР)` and `круто (с точки зрения наших оппонентов)`

#### Scenario: Opening guillemet follows a word in prose
- **WHEN** extracted prose has an opening guillemet directly after a word in the PDF word sequence
- **THEN** the reconstructed text separates the word and quote, as in `как «сопливость»`, `про «суть»`, `по «несанкционированным» маршрутам`, and `за „фонды поддержки“`

#### Scenario: Closing quote precedes a following word
- **WHEN** a quoted phrase is followed by a word in the PDF word sequence
- **THEN** the reconstructed text separates the closing quote from that word, as in `„ехать“ из`, `„мир“ на`, `„грязной бомбы“ в`, and `„Грязная бомба“ использует`

#### Scenario: Latin and Cyrillic text meet at a word boundary
- **WHEN** adjacent PDF words cross between Latin and Cyrillic letters and geometry reports a narrow gap
- **THEN** the reconstructed text separates the words, as in `из Rаpporteur` and `такую как Wildberries`

#### Scenario: A letter is followed by a number
- **WHEN** adjacent PDF words place a number directly after a word and geometry reports a narrow gap
- **THEN** the reconstructed text separates them, as in `после 4`, `марте 2026`, and `войны 28`

#### Scenario: A Cyrillic preposition is followed by a number
- **WHEN** a number directly follows a Cyrillic preposition in the PDF word sequence and geometry reports a narrow gap
- **THEN** the reconstructed text separates them, as in `с 8,372`

#### Scenario: Closing punctuation remains adjacent
- **WHEN** a PDF word sequence contains a comma or closing parenthesis after a word
- **THEN** reconstructed text keeps that punctuation adjacent to the preceding word

### Requirement: Remove CrimsonAnalytics publication header before the article title
The system SHALL omit recognizable CrimsonAnalytics branding and publication date and reading-duration metadata that precede an identifiable article title.

#### Scenario: CrimsonAnalytics publication metadata precedes the headline
- **WHEN** a PDF begins with CrimsonAnalytics branding, a publication date and time, a reading duration, and then an identifiable article headline
- **THEN** extracted text and published HTML omit the branding and metadata and begin with the article headline

### Requirement: Preserve lexical hyphens across visual line wraps
The system SHALL retain lexical hyphens when a hyphenated word or compound wraps across lines or pages without whitespace. A line-ending hyphen is a word hyphenation break only if the last non-space character before it is a letter or digit; a standalone hyphen after punctuation or space follows normal line and paragraph separation rules. Remove the hyphen only when Russian lexical data confirms the joined word and rejects the hyphenated form; otherwise preserve it and join without whitespace.

#### Scenario: Russian lexical compound wraps between its components
- **WHEN** a PDF line ends with `проповедники-` and the next line begins with `фундаменталисты`
- **THEN** reconstructed text joins the lines as `проповедники-фундаменталисты`

#### Scenario: Russian hyphenated adverb wraps between its components
- **WHEN** a visual line or page ends with `во-` and the next begins with `вторых`
- **THEN** extracted text and published HTML preserve the hyphen and contain `во-вторых`

#### Scenario: Other lowercase Russian lexical compounds wrap within a page or across a page boundary
- **WHEN** a visual line or page ends with `какой-` before `либо`, or `государств-` before `членов`
- **THEN** extracted text and published HTML preserve the lexical hyphen and join each continuation without whitespace, as `какой-либо` and `государств-членов`

#### Scenario: Capitalized Russian lexical compounds wrap across visual lines
- **WHEN** a visual line ends with `Украина-` before `Россия`, `Косиняк-` before `Камыш`, or `Эр-` before `Рияде`
- **THEN** extracted text and published HTML preserve the lexical hyphen and join the components without whitespace as `Украина-Россия`, `Косиняк-Камыш`, and `Эр-Рияде`

#### Scenario: Russian discretionary word hyphens wrap across a visual line
- **WHEN** a visual line ends with `пристрасти-` before `лись` or `неискушен-` before `ными`, and Russian lexical data identifies the joined word without a hyphen
- **THEN** extracted text and published HTML join the word fragments without a hyphen or whitespace as `пристрастились` and `неискушенными`

#### Scenario: Russian lexical data identifies a discretionary hyphen in an unlisted word
- **WHEN** a visual line ends with a Russian word fragment and a hyphen before a continuation, and Russian lexical data identifies the concatenated form as a word while the hyphenated form is not lexical
- **THEN** extracted text and published HTML remove the discretionary hyphen and join the fragments without whitespace

#### Scenario: Russian lexical data identifies a lexical hyphen in an unlisted compound
- **WHEN** a visual line ends with a Russian lexical component and a hyphen before a continuation, and Russian lexical data identifies the hyphenated form as lexical
- **THEN** extracted text and published HTML preserve the hyphen and join the components without whitespace

#### Scenario: Hyphen reconstruction works across a page boundary
- **WHEN** a lexical or discretionary Russian hyphen break occurs between adjacent PDF pages
- **THEN** extracted text and published HTML apply the same lexical classification and joining behavior as for a break within a page

#### Scenario: Numeric prefix hyphen before a lowercase Cyrillic continuation
- **WHEN** a visual line or page ends with `18-` and the next begins with `летняя`
- **THEN** extracted text and published HTML preserve the hyphen and contain `18-летняя` without whitespace around the hyphen

#### Scenario: Latin or mixed-script stem hyphen before a lowercase continuation
- **WHEN** a visual line ends with a stem containing non-Cyrillic letters or digits followed by a hyphen, such as `PDF-` or `18-` with Latin continuation, and Russian lexical data does not confirm a discretionary join
- **THEN** extracted text and published HTML preserve the hyphen and join the fragments without whitespace

#### Scenario: Unrecognized Russian fragments retain their hyphen
- **WHEN** a visual line ends with Cyrillic fragments joined by a hyphen whose concatenated and hyphenated forms are both unrecognized by Russian lexical data
- **THEN** extracted text and published HTML preserve the hyphen and join the fragments without whitespace

#### Scenario: Line hyphen is not removed when next fragment is not a lexical continuation
- **WHEN** a line ends with a non-Russian or numeric stem and hyphen and the next line begins with an uppercase or non-letter character that does not establish a hyphenated line continuation
- **THEN** the hyphen is preserved and normal line or paragraph separation rules apply without stripping the hyphen

#### Scenario: Standalone trailing hyphen after punctuation does not merge a following paragraph
- **WHEN** an italic line ends with `— Мир может быть непознаваем, но быть при этом вполне материален? -` separated from a following non-italic line beginning `но, если будем` by a large vertical paragraph gap
- **THEN** extracted text and published HTML keep the italic line and the following non-italic line in separate paragraphs with no glued `?-но` or `?но` junction

#### Scenario: Standalone trailing hyphen is not treated as word hyphenation on a normal line gap
- **WHEN** a line ends with a punctuation mark or closing quote followed by a hyphen token such as `? -` and the next line begins with lowercase text on a normal line gap
- **THEN** the hyphen is not classified as a word hyphenation break and the lines are joined according to ordinary continuation and paragraph rules rather than stripping or gluing the hyphen

#### Scenario: Standalone trailing hyphen keeps a separator from following lowercase text
- **WHEN** a line ends with a standalone hyphen token after punctuation such as `? -` and the following line begins with lowercase text
- **THEN** reconstructed text and published HTML separate the hyphen and the following text with a paragraph break or a space and never produce a glued `?-но` or `?но` junction

### Requirement: Preserve supported public folder input hosts
The system SHALL continue accepting configured public folder input URLs only on `cloud.mail.ru` and `disk.yandex.ru`, subject to their existing URL shape and validation rules. Download destination host policy SHALL NOT broaden input URL validation.

#### Scenario: Configure a Mail Cloud public folder
- **WHEN** an operator provides a supported HTTPS public folder URL on `cloud.mail.ru`
- **THEN** the system accepts it using the existing Mail Cloud path and validation rules

#### Scenario: Configure a Yandex Disk public folder
- **WHEN** an operator provides a supported HTTPS public folder URL on `disk.yandex.ru`
- **THEN** the system accepts it using the existing Yandex Disk path and validation rules

#### Scenario: Configure a public folder URL on another host
- **WHEN** an operator provides a public folder URL on a host other than `cloud.mail.ru` or `disk.yandex.ru`
- **THEN** the system rejects it even if that host is publicly reachable

### Requirement: Report actionable errors for failed PDFs
When processing a PDF fails, the system SHALL retain and show an actionable error for that specific file, including its filename and the processing stage or concrete failure reason, without exposing credentials or ephemeral download secrets.

#### Scenario: A PDF fails during scheduled refresh
- **WHEN** processing a discovered PDF fails during a scheduled refresh
- **THEN** the refresh result identifies the filename and its specific failure reason instead of reporting only a generic PDF extraction failure

#### Scenario: An operator reviews a failed PDF
- **WHEN** an operator opens the PDF review queue for a failed document
- **THEN** the document displays its filename and actionable stored failure reason

#### Scenario: A failed PDF is retried successfully
- **WHEN** a retry successfully processes a previously failed PDF
- **THEN** the stored failure reason is cleared and the document is no longer reported as needing attention for that failure

### Requirement: Embed optimized PDF images near their original reading positions
The system SHALL include supported embedded PDF images in processed article HTML near the text at their original page positions, preserving page reading order.

#### Scenario: Article contains positioned images
- **WHEN** an eligible PDF contains extractable text and embedded images with page positions
- **THEN** processed HTML includes each successfully processed image near the corresponding text in page reading order

#### Scenario: Image position cannot be determined
- **WHEN** an embedded image has no usable page position
- **THEN** the image is placed after the text for its page and before content from later pages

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

### Requirement: Optimize inline PDF images for web publication
The system SHALL convert embedded images to a browser-supported lossy format, limit output width to 1200 pixels, compress at quality 80, and remove image metadata before embedding.

#### Scenario: Image exceeds the width limit
- **WHEN** an extracted image is wider than 1200 pixels
- **THEN** the embedded image is resized to no more than 1200 pixels wide while preserving its aspect ratio

#### Scenario: Image already fits the width limit
- **WHEN** an extracted image is 1200 pixels wide or narrower
- **THEN** its width is not increased and it is compressed at quality 80 with metadata removed

#### Scenario: Source image format is not supported for web output
- **WHEN** an extracted image uses a format that the selected web output format cannot encode directly
- **THEN** the system decodes and converts it before lossy compression and embedding

#### Scenario: PDF image uses JPEG 2000 encoding
- **WHEN** an eligible PDF contains an embedded image using the `/JPXDecode` filter
- **THEN** the system decodes the image and processes it through the same sizing, compression, and inline embedding requirements

### Requirement: Keep embedded image markup safe and bounded
The system SHALL publish image data only through validated inline data URIs in the allowed image format, without arbitrary attributes or externally loaded image URLs.

#### Scenario: Processed image is embedded
- **WHEN** processed HTML includes an image
- **THEN** the image source is an inline data URI for the selected image format and the markup contains no executable content or unsafe attributes

#### Scenario: Image processing fails
- **WHEN** an embedded image cannot be decoded, converted, or compressed
- **THEN** the system omits that image and continues publishing the successfully extracted article text and other images

### Requirement: Preserve PDF blockquotes across page and image boundaries
The system SHALL preserve one continuous blockquote from the first text segment marked by an orange vertical quote rule through the last such segment, including all intervening text and images across paragraphs and page boundaries.

#### Scenario: Multiple paragraphs and an image lie within one orange-rule quote span
- **WHEN** orange vertical quote rules mark text before and after intervening paragraphs and an embedded image
- **THEN** all text from the first marked segment through the last marked segment and the image remain within one blockquote in reading order

#### Scenario: Quote span crosses page boundaries
- **WHEN** orange vertical quote rules mark segments on consecutive pages with intervening unmarked text or images
- **THEN** the entire span between the first and last marked segments remains inside one blockquote

#### Scenario: Ordinary prose follows a completed quote
- **WHEN** an orange-rule quote ends and ordinary unmarked prose follows it
- **THEN** the ordinary prose is rendered outside the blockquote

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

### Requirement: Normalize spacing in uppercase ampersand initialisms
The system SHALL remove extraction-inserted whitespace between the ampersand and following uppercase letter in single-letter uppercase ampersand initialisms, consistently in extracted text, first-page text, HTML, and Markdown, while preserving other text and whitespace.

#### Scenario: Normalize spaces within uppercase ampersand initialisms
- **WHEN** extracted text contains `S& P`, `E& Y`, or `M& A` as uppercase ampersand initialisms
- **THEN** extracted text, first-page text, HTML, and Markdown contain `S&P`, `E&Y`, and `M&A` respectively, with other text and whitespace preserved
