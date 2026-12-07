# Design

## Context

See proposal.md - Why. `page_boundary_continues` is the shared decision used by normalized text and HTML paragraph assembly. It already checks sentence-ending punctuation, heading candidates, font-size similarity, inline style compatibility, and left alignment. Uppercase continuation currently depends on a few narrow lexical and parenthesis cases, which misses the supplied unfinished honorific and quoted-name continuations, as well as a surname completing an unfinished phrase.

## Goals / Non-Goals

**Goals:**
- Recognize uppercase starts that complete syntactically unfinished prose across a page boundary.
- Keep the decision bounded by existing style, size, alignment, heading, and sentence-ending safeguards.
- Keep normalized text and HTML paragraph boundaries consistent and invalidate stale cached extraction output.

**Non-Goals:**
- Introduce a full Russian grammar parser or external dependency.
- Change within-page large-gap or lowercase continuation behavior.
- Merge uppercase text solely because it follows a page boundary.

## Decisions

- Extend the shared page-boundary classifier with a reusable syntactic-continuation signal for uppercase starts. Avoid adding document-specific exceptions for `Его Превосходительству` and `форсирования Мары`; use the supplied cases to guide a bounded local heuristic for unfinished constructions.
- Retain the existing terminal punctuation and heading checks, then require compatible body typography, style, and alignment before joining. This preserves evidence that a new paragraph begins and prevents capitalization alone from deciding the boundary.
- Add focused line-level regression cases for all three reported page transitions and for a completed sentence followed by a new uppercase paragraph. The existing helpers exercise both text normalization and HTML generation without adding the user PDFs as repository fixtures.
- Increment `EXTRACTION_PIPELINE_REVISION` so cached text and HTML are regenerated under the corrected behavior.

## Risks / Trade-offs

- [A broad uppercase rule could merge a genuine paragraph break when prose ends without punctuation] → Require syntactic continuation evidence and compatible typography, styling, alignment, and non-heading classification; retain a completed-sentence negative case.
- [Local syntax cues may not cover every language construction] → Keep the classifier isolated and add future examples as regression cases rather than accumulating publication-specific exceptions.

## Migration Plan

Advance the extraction pipeline revision with the classifier change. Existing cache fingerprinting will cause unchanged source PDFs to be re-extracted. Reverting the code and revision restores the previous cache identity.
