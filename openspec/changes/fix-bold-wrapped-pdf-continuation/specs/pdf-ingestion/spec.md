# Spec Delta

## MODIFIED Requirements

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
