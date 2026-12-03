# Design

## Context

See proposal.md for the motivation and specs/pdf-ingestion/spec.md for the behavior contract. `page_boundary_continues` currently accepts lowercase starts and a few explicit uppercase cases, including open parentheses and text ending in `группы`. It rejects most uppercase starts when the previous page ends without terminal punctuation, even when the fragment is grammatically incomplete. Existing size, style, and alignment checks provide safeguards against joining unrelated paragraphs.

## Goals / Non-Goals

**Goals:**

- Recognize the supplied unfinished phrase ending in `бояться` followed by its uppercase object on the next page.
- Keep completed sentences and unrelated uppercased paragraph starts separate.
- Preserve existing continuation cases and cached extraction correctness.

**Non-Goals:**

- Add a general Russian NLP or sentence parsing dependency.
- Treat capitalization alone as evidence that paragraphs continue.
- Change within-page paragraph reconstruction beyond shared helper behavior required by the regression.

## Decisions

### Add conservative evidence for an unfinished uppercase continuation

Retain the terminal-punctuation guard and existing page-boundary cues. Add a narrow syntactic cue for an unfinished phrase whose governing word requires a complement, starting with the supplied `бояться` case. Accept the uppercase continuation only when the existing text-size, style, and alignment checks also pass. Expand this cue only alongside concrete regression examples.

An alternative is to accept any uppercase next-page word after text without terminal punctuation. That would join genuine new paragraphs and is rejected. A full Russian parser could generalize grammatical judgments but adds dependency and maintenance cost beyond the supplied bug.

### Cover both the positive and negative boundaries

Add tests that assert the supplied phrase joins in extracted text and HTML, and that an uppercase new paragraph after a completed sentence remains separate. Retain the existing page-boundary continuation tests.

### Bump the extraction pipeline revision

Increment `EXTRACTION_PIPELINE_REVISION` so cached PDFs are reprocessed with the new page-boundary decision.

## Risks / Trade-offs

- [A narrow lexical cue may miss other unfinished uppercase continuations] -> Add additional cues only with concrete source examples and paired paragraph-boundary regression coverage.
- [A cue may join a genuine paragraph that happens to end with the same word] -> Require compatible body typography and alignment, and retain tests proving completed sentence boundaries stay separate.
- [Cached entries continue displaying the old paragraph split] -> Include the pipeline revision bump in the implementation and verify cache invalidation.

## Migration Plan

No schema or user data migration is needed. Deploy the continuation change with a pipeline revision bump so normal refresh processing regenerates cached extraction. Rolling back restores the previous behavior and revision; cached output remains readable.
