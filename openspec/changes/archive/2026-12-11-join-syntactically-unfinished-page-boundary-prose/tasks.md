# Tasks

## 1. Page-boundary continuation behavior

- [x] 1.1 Add regression coverage for the supplied `...упомянутом ув. Петром` / `Риме...` page boundary, asserting one paragraph in extracted text and HTML, and retain a completed-sentence uppercase-start counterexample; verify the focused PDF processing tests pass.
- [x] 1.2 Extend the shared page-boundary classifier with conservative syntactic evidence for unfinished modifier/head phrases, keeping existing style, size, alignment, and heading safeguards; verify all page-boundary continuation tests pass.

## 2. Cache invalidation

- [x] 2.1 Increment the PDF extraction pipeline revision so cached documents are reprocessed with the new paragraph behavior; verify the cache fingerprint includes the new revision and run the focused PDF processing test suite.
