# Proposal

## Why

Page-boundary joining in PDF extraction only joins an uppercase-starting next page when the previous line matches a narrow list of hardcoded words and shapes (`группы`, `бояться`, `если`, `-ого/-его` modifiers, or multi-word name chains). In a supplied Skladchik/Reuters PDF, a page ends with `... все их рано или поздно поглотило вечное проклятие` and the next begins `Востока — вечная варварская угроза ...`, producing a reader-visible paragraph break mid-sentence. Other fixture PDFs show the same failure with different words (`... через превращение]` / `Вашингтона ...`, `... о которых говорил` / `Маск] ...`), so adding more literal words will keep recurring.

## What Changes

- Add a general page-boundary continuation cue based on layout: join an uppercase-starting next page when the previous line ends in a letter (no sentence-ending punctuation), is not a heading, has compatible left alignment, font size, and style, and fills most of the body column width (its right edge reaches at least ~85% of the column width from its own left edge, indicating the line was cut by the bottom of the page rather than ending naturally).
- Retain existing punctuation, abbreviation, quote, hyphenation, and lexical continuation rules unchanged so current behavior and regressions are preserved.
- Track line right edges on `StyledLine` and compute a shared body column right edge for both plain-text and HTML/Markdown rendering paths.
- Increment `EXTRACTION_PIPELINE_REVISION` so cached PDFs re-extract under the new rule.

## Capabilities

### New Capabilities

### Modified Capabilities

- `pdf-ingestion`: Add a requirement covering layout-based joining of full-width unpunctuated page-ending lines whose mid-sentence continuation starts with an uppercase word on the next page.

## Impact

- Affected code: `src/pdf/layout.rs` (`StyledLine`, page-boundary predicates, `pages_to_text`, body metrics helper), `src/pdf/render.rs` (`PageBlockBuilder` and `lines_and_images_to_html` call sites and test fixtures), `src/pdf/test_support.rs` (line constructors), and `src/pdf/extract.rs` (`EXTRACTION_PIPELINE_REVISION`).
- Tests: unit regressions for reported positive and negative page-boundary pairs; verification against local fixture PDFs to confirm no new paragraph merges regressions.
- Cache: existing cached extractions are reprocessed on the next refresh because the pipeline revision changes. Previously published entries update through the normal refresh flow.
