# Tasks

## 1. Unify abbreviation-aware continuation decisions

- [x] 1.1 Add a conservative matcher for recognized prose abbreviations, including `ув.` and multi-token forms such as `т. д.`, and use shared continuation evidence for page boundaries and large within-page gaps; verify existing continuation and paragraph-boundary unit tests remain valid.
- [x] 1.2 Add regression tests for lowercase continuation after `ув.` across a page boundary and after another recognized abbreviation, uppercase continuation where the abbreviation and syntax support it, and genuine paragraph boundaries after ordinary sentence-ending periods; verify reconstructed text and HTML keep the expected paragraph structure.
- [x] 1.3 Add a regression test for abbreviation continuation across a large within-page gap and verify incompatible styling or alignment does not trigger a join.

## 2. Refresh cached extraction results

- [x] 2.1 Increment the PDF extraction pipeline revision and update its fingerprint expectation; verify unchanged source fingerprints produce the new processing revision so cached PDFs are reparsed.
