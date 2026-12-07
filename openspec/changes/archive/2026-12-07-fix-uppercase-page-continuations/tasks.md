# Tasks

## 1. Recognize unfinished uppercase page continuations

- [x] 1.1 Extend the shared page-boundary continuation classifier to recognize syntactically unfinished uppercase continuations while retaining sentence-ending, heading, font-size, style, and alignment safeguards; verify focused regressions join all three supplied examples in normalized text and HTML.
- [x] 1.2 Add a paired regression where a completed sentence is followed by a new uppercase paragraph at a page boundary; verify text and HTML preserve the paragraph break and run the focused PDF processing tests.

## 2. Refresh cached extraction results

- [x] 2.1 Increment the PDF extraction pipeline revision and update its fingerprint expectation; verify unchanged source fingerprints receive the new revision and existing cache invalidation coverage passes.
