# Proposal

## Why

The December 29 Skladchik PDF ends page 2 with “если” and begins page 3 with “Гавана”. The reader displays a paragraph break inside the conditional sentence.

## What Changes

- Join a Russian conditional clause that starts with an uppercase word on the next page when the preceding page ends with the standalone conjunction `если` and the body text has compatible layout and styling.
- Apply the join to extracted text and published HTML so Markdown export also preserves the paragraph.
- Refresh cached extractions through the existing pipeline revision mechanism.

## Capabilities

### New Capabilities

### Modified Capabilities

- The `pdf-ingestion` capability explicitly covers conditional clauses that continue across page boundaries.

## Impact

The shared PDF page-boundary rule, extraction cache revision, and PDF layout regression tests are affected.
