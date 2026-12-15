# Proposal

## Why

PDFs can split a person’s name across a page boundary, causing the reader to render the continuation as a separate paragraph. In the supplied article, page one ends with “Гай Юлий Цезарь” and page two begins with “Август Германик пришёл к власти”, breaking a single sentence and name sequence. The parser should recognize likely proper-name continuations while retaining genuine paragraph boundaries.

## What Changes

- Extend PDF page-boundary paragraph joining to cover likely multi-part proper names that continue across pages.
- Require compatible body-text styling and alignment, and preserve existing safeguards against joining after sentence-ending punctuation or promoting headings.
- Add regression coverage for the supplied name sequence and representative proper-name forms, alongside cases where a new paragraph begins with a capitalized name.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Define when a capitalized proper-name sequence can continue across an adjacent page boundary and when a paragraph boundary must remain.

## Impact

- `src/pdf_processing.rs` page-boundary continuation logic and its regression tests.
- `openspec/specs/pdf-ingestion/spec.md` requirement and scenarios for joining wrapped text across PDF pages.
