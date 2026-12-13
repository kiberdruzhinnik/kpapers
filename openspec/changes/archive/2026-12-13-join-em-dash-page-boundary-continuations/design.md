# Design

## Context

See proposal.md for the observed extraction error and specs/pdf-ingestion/spec.md for the behavior contract. Page-boundary continuation is currently inferred from the prior line's ending, the next line's first character, and compatible text style and position. The existing logic rejects punctuation-led continuation when the next page starts with an em dash.

## Goals / Non-Goals

**Goals:**
- Recognize an em dash at the beginning of the next page as a continuation cue when the prior text is syntactically unfinished and style and layout agree.
- Keep completed sentences and genuine paragraph boundaries separate.
- Preserve the em dash with a whitespace separator in reconstructed prose.

**Non-Goals:**
- Change handling of em dashes within a page.
- Infer continuation from an em dash alone when the prior sentence is complete.
- Change page extraction, text styling, or paragraph rules unrelated to page boundaries.

## Decisions

- Add em-dash handling to the existing page-boundary continuation decision, alongside its current continuation cues. Treat the dash as continuation evidence only after checking that the preceding text is unfinished, then retain the existing compatible size, style, and position checks.
- Reuse the existing page-boundary separator behavior so the em dash is joined with a space and both plain text and HTML stay consistent. A separate paragraph remains the result when the prior text ends as a complete sentence or layout indicates a boundary.
- Cover both positive and negative cases in focused unit tests near the existing page-boundary continuation tests. Use the supplied prose excerpt as the positive example and a completed preceding sentence followed by a dash-led paragraph as the false-positive guard.

## Risks / Trade-offs

- [Risk] Em dash usage can introduce a new paragraph as well as continue a sentence → require unfinished preceding text and compatible layout and styling, and test a paragraph-boundary counterexample.
- [Risk] The text extractor may include leading whitespace before the em dash → normalize leading whitespace for cue detection while preserving the reconstructed separator and dash.
