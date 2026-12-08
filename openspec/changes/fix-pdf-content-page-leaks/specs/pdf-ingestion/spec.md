# Spec Delta

## MODIFIED Requirements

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

