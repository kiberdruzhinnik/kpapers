# Spec Delta

## MODIFIED Requirements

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
The system SHALL combine the visual lines of a supplied CrimsonAnalytics headline into one `<h2>` and keep the following literal Markdown disclaimer in its own bold paragraph.

#### Scenario: Parse the supplied Coffee with a Banker headline and disclaimer
- **WHEN** the PDF contains the headline beginning `[Кофе с банкиром] Последствия поражения Трампа` and ending `заработках на деклассированных элементах и спонсорах Демпартии.` across wrapped lines, followed by `**это не инвестиционные рекомендации**`
- **THEN** published HTML begins with the complete headline in one `<h2>`, followed by `<p><strong>**это не инвестиционные рекомендации**</strong></p>`

#### Scenario: Reconstruct the supplied Novostnoy Desk headline
- **WHEN** the PDF headline begins `[Новостной деск] Новый импичмент Трампу` and continues on visually continuous lines through `гражданской войны внутри американской силовой элиты`
- **THEN** published HTML begins with the complete headline `[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты` in one `<h2>`, followed by the disclaimer in its own bold paragraph

### Requirement: Keep ordinary prose as paragraph content
Font size or spacing alone SHALL NOT cause ordinary prose to be classified as a heading. Text that would otherwise be classified below `<h3>` SHALL remain paragraph content formatted with `<b>` when corroborating typography and layout identify it as a deeper heading.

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

### Requirement: Combine wrapped heading lines
Visual continuation lines of one logical heading SHALL be combined with whitespace between words.

#### Scenario: Keep a wrapped document title as one heading
- **WHEN** the document title wraps across multiple PDF lines but remains one logical title
- **THEN** all title text is rendered in one `<h2>` with spaces between the wrapped lines, not split into separate heading levels

#### Scenario: Keep a wrapped section headline as one heading
- **WHEN** a top-level section heading wraps across multiple PDF lines but remains one logical heading
- **THEN** all heading text is rendered in one `<h3>` with spaces between the wrapped lines
