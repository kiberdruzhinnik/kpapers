# Spec Delta

## MODIFIED Requirements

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
