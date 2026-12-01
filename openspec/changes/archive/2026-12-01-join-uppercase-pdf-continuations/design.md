# Design

## Context

See proposal.md for the motivation. PDF paragraph assembly has separate continuation decisions for page boundaries and large within-page gaps in `src/pdf_processing.rs`. Extracted text and HTML both depend on these decisions. Existing tests cover lowercase continuations, parentheticals, honorifics, and completed paragraph boundaries.

## Goals / Non-Goals

**Goals:**
- Join all four reported continuations in extracted text and HTML.
- Preserve true paragraph boundaries and existing heading handling.
- Keep the change local to PDF paragraph reconstruction without adding dependencies.

**Non-Goals:**
- Add general Russian syntactic parsing or a language model.
- Change ordinary line wrapping or hyphen reconstruction beyond these continuation cases.

## Decisions

- Extend existing continuation checks rather than adding a post-processing text rewrite. Keep page-boundary and large-gap decisions distinct because their layout evidence differs.
- Accept uppercase or opening-quote continuations only with corroborating evidence: unfinished preceding text, compatible body font/style and alignment, and no heading or completed-sentence signal. An open parenthetical continues across a page boundary even when its next text begins uppercase.
- Exercise both extracted text and HTML. Tests should include the two uppercase page-boundary cases, both quoted large-gap cases, and negative cases for completed sentences and genuine paragraph boundaries.
- Use focused lexical, punctuation, and layout heuristics already available in the parser. Avoid a new grammar dependency.

## Risks / Trade-offs

- [Punctuationless paragraph endings could be mistaken for unfinished text] → Require compatible layout and styling, reject heading candidates, and retain genuine-boundary regressions.
- [Text and HTML assembly could diverge] → Assert both outputs for all four reported cases.
- [A broad uppercase rule could merge new paragraphs] → Do not use capitalization alone; require unfinished text and corroborating layout/style evidence.
