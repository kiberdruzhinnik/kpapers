# Tasks

## 1. PDF paragraph continuity

- [x] 1.1 Recognize a standalone trailing `если` as evidence for an uppercase page continuation in the shared layout predicate. Add and run plain-text and HTML regression tests for the reported boundary and negative cases covering a longer word ending in the same letters, a completed sentence, and incompatible alignment.
- [x] 1.2 Bump the extraction pipeline revision and verify that the generated cache identity incorporates the new revision through the existing cache key formatter.

## 2. Verify local PDF export

- [x] 2.1 Export the attached December 29 PDF with `kpapers-extract` and verify that Markdown contains `если Гавана предпримет ответные меры.` within one paragraph across source pages 2 and 3.
