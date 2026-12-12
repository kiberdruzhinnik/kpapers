# Spec Delta

## ADDED Requirements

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
