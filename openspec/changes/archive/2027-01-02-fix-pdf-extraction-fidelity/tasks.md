# Tasks

## 1. Preserve standalone page artwork

- [x] 1.1 Add the bounded full-page fallback for image-empty pages with no prose or only a printed page label; add unit and native regressions for small artwork and blank pages, and verify them with the focused native PDF test.
- [x] 1.2 Document the fallback behavior and rendering limits in `docs/pdf-behavior.md`; verify the page-label-only and blank-page cases are described accurately.

## 2. Make promotion classification specific

- [x] 2.1 Recognize leading `Реклама`, `Реклама:`, and `Реклама.` labels without treating later body mentions of `реклама` as sufficient; add and pass classifier regression tests.
- [x] 2.2 Update `docs/pdf-behavior.md` to describe the leading-label rule; verify the documentation distinguishes article prose from explicit labels.

## 3. Refresh cached outputs and validate the pipeline

- [x] 3.1 Advance the extraction revision and derive cache fingerprints from that revision; update cache documentation and tests, then verify the fingerprint uses the current revision.
- [x] 3.2 Run `go test ./internal/pdf ./internal/services` and the full native-tag PDF and service test suites; verify both complete without failures.
- [x] 3.3 Recheck the audited corpus page report and screenshot archive; verify every manifest page has a screenshot, flagged pages have a documented explanation, and the archive passes integrity checking.
