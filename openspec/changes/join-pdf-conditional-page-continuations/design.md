# Design

## Context

The plain-text and HTML renderers share the page-boundary predicate in `src/pdf/layout.rs`. Its uppercase branch checks the preceding line for evidence of unfinished prose. Cached extractions use the pipeline revision in `src/pdf/extract.rs`.

## Goals

Use the shared decision for the conditional clause and refresh applicable cached extractions through the normal refresh flow.

## Decisions

- Recognize `если` case-insensitively as the entire final token in the preceding line. Add it to the existing uppercase continuation cues and retain the sentence-ending punctuation, heading, typography, and alignment checks.
- Increment the extraction pipeline revision so the next refresh reprocesses cached results under the updated rule.

## Risks / Trade-offs

A suffix match would incorrectly treat a word ending in the same letters as a continuation cue. Cover that boundary with a negative regression case, alongside completed sentences and incompatible alignment.
