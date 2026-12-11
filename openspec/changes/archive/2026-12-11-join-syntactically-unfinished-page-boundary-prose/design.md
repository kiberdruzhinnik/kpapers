# Design

## Context

See `proposal.md` for the motivating extraction failure. `page_boundary_continues` in `src/pdf_processing.rs` currently joins some uppercase continuations only when a small set of structural or lexical signals apply. The reported fragment ends with a personal name, while the next page begins with the noun completing its modifier phrase, so none of the current signals applies. The existing classifier already checks font size, styling, alignment, and heading cues; those safeguards should remain in force.

## Goals / Non-Goals

**Goals:**

- Recognize a conservative class of syntactically unfinished phrases whose continuation begins with an uppercase word, including a modifier phrase whose head noun starts the next page.
- Preserve genuine paragraph boundaries when the preceding sentence is complete or the layout indicates a new paragraph.
- Keep extracted plain text and rendered HTML paragraph boundaries consistent.

**Non-Goals:**

- Add general-purpose Russian NLP, morphology, or an external dependency.
- Reflow paragraphs within a page beyond existing behavior.
- Change heading detection or the existing continuation cases except where they share the page-boundary decision.

## Decisions

- Extend the existing continuation evidence in `page_boundary_continues` rather than creating a separate post-processing pass. This keeps the decision based on adjacent page lines and lets both text and HTML rendering use the same result.
- Treat syntactic incompleteness as necessary but insufficient evidence for an uppercase continuation. The implementation should recognize unfinished modifier/head constructions through a narrow, documented set of linguistic forms instead of accepting any uppercase next-page text. Matching body-text size, styling, and left alignment remain required, and heading candidates or completed-sentence endings remain boundaries unless a currently recognized abbreviation rule applies.
- Do not hardcode the supplied full sentence. Add the supplied `...упомянутом ув. Петром` / `Риме...` fragment as a regression case, alongside cases where a complete sentence followed by an uppercase paragraph stays split. This checks the observable behavior while keeping the rule reusable.
- Avoid a new dependency. A language model or morphology library would add cost and operational complexity disproportionate to this narrow line-boundary decision; if the conservative pattern cannot be made reliable, retain the boundary and revisit with more examples.

## Risks / Trade-offs

- [A linguistic pattern may match a genuine paragraph start] -> Require compatible styling, size, alignment, and non-heading classification; retain a completed-sentence counterexample.
- [A conservative pattern may miss other grammatical continuations] -> Add patterns only when supported by a concrete PDF example and regression coverage; do not infer continuation from capitalization alone.
- [Text and HTML can diverge if separate logic is introduced] -> Keep the page-boundary decision in the shared existing classifier.

## Migration Plan

No data migration is needed. Increment the extraction pipeline revision when implementation changes output so cached PDFs are reprocessed under the updated continuation behavior. Rollback consists of reverting the classifier change and restoring the prior revision behavior.
