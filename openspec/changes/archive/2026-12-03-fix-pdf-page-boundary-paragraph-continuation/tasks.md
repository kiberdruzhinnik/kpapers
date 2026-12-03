# Tasks

## 1. Recognize unfinished uppercase page continuations

- [x] 1.1 Extend page-boundary continuation evidence for the supplied `бояться` / `Фукусимы-на-Одере` case while retaining typography and alignment checks; add regression assertions for joined text and HTML plus a separate uppercase paragraph after a completed sentence, and verify the focused PDF processing tests pass.

## 2. Refresh cached extraction

- [x] 2.1 Increment the PDF extraction pipeline revision and verify unchanged source files are reprocessed with the new paragraph structure using the existing cache invalidation coverage.
