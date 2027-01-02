# Tasks

## 1. Sponsr body preservation

- [x] 1.1 Keep Sponsr metadata removal scoped to the publication boundary and cover a body paragraph containing a date and time; verify with `go test ./internal/pdf -run 'TestSponsrMetadataDetectionKeepsLongBodyWithDateAndTime|TestSponsrTitleRepairRestoresTitleAndPreservesBodyBlocks'`.
- [x] 1.2 Document the boundary behavior in `docs/pdf-behavior.md` and verify the description agrees with the Sponsr regression cases.

## 2. Glyph recovery and initialism output

- [x] 2.1 Add focused source-backed recovery cases for complete numeric values and URLs, including ambiguous recovery; verify recovered tokens have no internal spaces and ambiguous characters are not guessed with `go test -tags pdf_oxide_native ./internal/pdf -run 'TestRecoveryKeepsNumericValuesAndURLsContiguous'`.
- [x] 2.2 Add a cross-representation regression for `S& P`, `E& Y`, and `M& A`; verify full text, first-page text, HTML, and Markdown contain the normalized forms while unrelated whitespace remains unchanged with `go test ./internal/pdf -run 'TestNormalizeAmpersandInitialisms'`.
- [x] 2.3 Refresh affected canonical golden outputs and document revision 63 behavior in `docs/testing.md` and cache documentation; verify the PDF package tests pass and documentation no longer describes an older processing revision.

## 3. Corpus and cache verification

- [x] 3.1 Verify unchanged source PDFs reprocess under revision 63 while a failed refresh retains the last successful output; verify with native `go test -tags pdf_oxide_native,netgo,osusergo ./internal/pdf -run 'TestPDFPipelineRevisionAndNativeFixtureProcessing|TestCacheFingerprintContainsNativeEngineAndCurrentPipelineRevision'` and `python3 tests/e2e/migration_rollback.py`.
- [x] 3.2 Review the 169 article-classified PDFs page by page using generated screenshots and the text comparison report; the saved review summary records every page inspected and no unresolved extraction errors.
