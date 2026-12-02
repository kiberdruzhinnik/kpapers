# Design

## Context

See proposal.md for the motivation and specs/pdf-ingestion/spec.md for the behavior contract. The current parser uses separate checks for page-boundary continuation and large within-page gaps. The page-boundary check rejects terminal periods before checking continuation cues; the large-gap check has a special case for `ув.` followed by uppercase text.

## Goals / Non-Goals

**Goals:**
- Make abbreviation handling consistent at page boundaries and large within-page gaps.
- Keep paragraph decisions conservative when text or layout does not support a continuation.

**Non-Goals:**
- Infer arbitrary abbreviations from every period-ended token.
- Add language detection or an external dependency.
- Change PDF text extraction or paragraph rules unrelated to continuation evidence.

## Decisions

- Use a shared continuation predicate for both page boundaries and large-gap line joins. This avoids the current mismatch where the same abbreviation is treated differently depending on where the break occurs.
- Recognize abbreviations through a small explicit set of prose forms, including `ув.` and multi-token forms such as `т. д.`. Do not classify every short token ending in a period as an abbreviation: ordinary sentence endings and initials can look similar, and a false positive can merge distinct paragraphs.
- Treat a lowercase next-line start after a recognized abbreviation as strong continuation evidence. Permit uppercase starts only when the abbreviation and surrounding syntax support continuation, preserving the existing honorific cases. In every case, require compatible text style and alignment; retain heading and paragraph-boundary checks.
- Evaluate abbreviation evidence before the generic terminal-period rejection. Ordinary periods remain insufficient evidence to join a break.
- Keep the recognized forms local to the PDF paragraph reconstruction logic; the existing Russian word dictionary classifies lexical words and does not provide abbreviation semantics.

## Risks / Trade-offs

- [The abbreviation set may miss less common forms] -> Keep the matcher easy to extend and add cases when document evidence demonstrates a need.
- [A recognized abbreviation can still occur at a genuine paragraph end] -> Require continuation cues from the following text plus compatible styling and alignment; retain explicit negative cases for sentence-ending periods and paragraph boundaries.
- [Uppercase continuations are ambiguous] -> Restrict them to abbreviation and syntax contexts that support continuation instead of treating capitalization alone as evidence.

## Migration Plan

No data migration is needed. The behavior applies when PDFs are parsed; existing cache revisioning should be advanced with the parser change so unchanged source files are reprocessed under the updated continuation rules. Rollback is the prior parser revision, which causes the normal cache invalidation path to reprocess files again.
