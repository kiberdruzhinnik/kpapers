# Proposal

## Why

The supplied PDF contains a normal body sentence that wraps after “призыв двух”. In the reader, the following lowercase continuation is separated into its own block and rendered bold, disrupting the sentence and implying a heading that is not present in the source.

## What Changes

- Keep visually continuous lowercase prose continuations in the same paragraph even when heading heuristics or extracted font metadata make the continuation line look heading-like.
- Join unfinished prose to an uppercase phrase in opening quotation marks across adjacent PDF pages when layout and styling are compatible.
- Prevent block-level heading formatting from adding bold to such a continuation; preserve genuine inline emphasis where the source clearly applies it.
- Omit the recognizable inline Skladchik promotional logo from article content while retaining unrelated images and vector figures.
- Reprocess cached PDFs when the extraction output contract changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Ensure unfinished prose and visually compatible lowercase continuation lines remain ordinary paragraph content rather than being split and promoted to bold heading content, and omit recognizable inline Skladchik promotional logos.

## Impact

- `src/pdf_processing.rs`: continuation and heading classification, HTML and plain-text grouping, inline image classification, regression coverage, and extraction pipeline revision if cached output changes.
- Published feed and export HTML for PDFs affected by the classification.
