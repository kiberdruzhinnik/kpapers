# Tasks

## 1. Word-hyphen eligibility and dash spacing

- [x] 1.1 Add shared `isWordHyphenPredecessor(r rune) bool` (letter or digit) and use it in `hyphenatedLineContinuation` (`internal/pdf/hunspell.go`) to require an alphanumeric character immediately before the trailing line hyphen before evaluating the lowercase/lexical continuation branch,; leave line-internal `suppressWordBoundarySpace` unchanged; verify `go test ./internal/pdf/ -run 'TestRussianLineHyphen|TestPushLineSeparator|TestPagesToText|TestWordSeparator|TestLayoutHyphenCases' -count=1` passes.
- [x] 1.2 Add pure-Go unit tests in `internal/pdf/hunspell_test.go` and `internal/pdf/layout_test.go` covering: `материален? -` + `но,` (both large-gap paragraph break in `LinesToHTML`/`pagesToText` and normal-gap non-gluing), `18-`/`30-` and `по`+`-` hyphens staying unspaced, and Markdown `_... -_` delimiter not adjacent to `но` (assert `HTMLToMarkdown` output contains `_— Мир` and no `?-_но`); verify `go test ./internal/pdf/ -count=1` passes.

## 2. Fill-and-stroke bold propagation

- [x] 2.1 In `buildWord` (`internal/pdf/bridge_layout.go`) set character `FontWeight` via `boolFontWeight(style.Bold || character.RenderMode == 2 || character.RenderMode == 6)` so stroked characters propagate through `WordFromChars` and `textLinesToStyledLines` run splitting; verify existing unit tests `go test ./internal/pdf/ -run 'TestBuildWord|TestBuildPageLayout|TestTextLinesToStyledLines|TestMergedWord' -count=1` pass.
- [x] 2.2 Add pure-Go tests (`internal/pdf/bridge_layout_test.go` or `layout_test.go`) asserting inline `RenderMode: 2` runs on a `FontWeightNormal` font produce `<strong>` only around stroked text in `LinesToHTML` and `**...**` in `HTMLToMarkdown`, bold+bold-stroke merges into one `<strong>` with no nested `<strong><strong>`, `RenderMode: 6` also yields bold, and `RenderMode: 3` does not; verify `go test ./internal/pdf/ -count=1` passes.

## 3. Pipeline revision and cache fingerprint bump

- [x] 3.1 Update `extractionPipelineRevision` to `61` and `CacheFingerprint` literal to `pdf-text-v61:pdf_oxide:` in `internal/pdf/extract.go`, update the expected fingerprint strings in `internal/pdf/extract_test.go`, `internal/pdf/extract_native_test.go`, and `internal/services/pdf_processor_test.go`, and verify `go test ./internal/pdf/ ./internal/services/ -run 'Fingerprint|Cache' -count=1` passes.

## 4. Real-PDF native regression fixtures and tests

- [x] 4.1 Copy the two attached source PDFs into `tests/fixtures/pdf-stroke-bold-join/20250529-mystic-age-safety-rules.pdf` (from `0aae5fc5-87f1-4560-8252-bf76b5e19cb9-dcc7582c-afce-4460-8383-3056f1a3f72c-pdf.pdf`) and `tests/fixtures/pdf-stroke-bold-join/20250518-labor-epoch-comparison.pdf` (from `0aae5fc5-87f1-4560-8252-bf76b5e19cb9-78bacd98-ea1c-4e8e-9f2f-08b051dce19e-pdf.pdf`); verify file sizes (~469 KB and ~227 KB) and `%PDF-` headers with `file` / `head -c 5`.
- [x] 4.2 Add native regression tests under `//go:build pdf_oxide_native && cgo` in `internal/pdf/` (reusing `processMigrationFixture` or adding a helper with `OutputPublication` and filename `"test.pdf"` or source-like names) asserting for PDF 1: separate `<p><em>...материален?-</em></p>` and `<p>но, если будем...` blocks, no `материален?-но` or `материален?но` in HTML/`FullText`/Markdown, `<strong>` around the stroked `что такое материя-то — мы уж точно познали` phrase (`1) ` outside `<strong>` as non-stroked in source), and no `?-_` broken Markdown delimiter; verify via the native build flags documented in `docs/pdf-extractor-cli.md` running `go test -tags pdf_oxide_native ./internal/pdf/ -run TestNativeDashHyphenAndStrokeBold -v -count=1`.
- [x] 4.3 Add native assertions for PDF 2 in the same native test group: `<strong>` containing `свой нынешний труд с собственным трудом 30` with `А как я могу сравнивать` outside `<strong>`, `30-летней давности?` present and `30летней` absent in HTML, Markdown, and `FullText`, plus `<strong>` around `усилий?` and `и правда отнимали`; verify the native test run passes as in 4.2.

## 5. Full verification and golden drift review

- [x] 5.1 Run full pure-Go test suites `go test ./internal/pdf/ ./internal/services/ ./internal/rss/ -count=1` and confirm `git status` shows only intended code, test, fixture, and OpenSpec changes; verify all pass.
- [x] 5.2 Build or link the pinned `pdf_oxide` 0.3.82 native library per `docs/pdf-extractor-cli.md`, run `go test -tags pdf_oxide_native ./internal/pdf/... -count=1` (and any extraction golden suite covering the 11 baseline fixtures), review any golden differences to confirm each is an intended `RenderMode` 2/6 `<strong>` addition or corrected dash-join, and confirm `openspec validate fix-pdf-join-and-stroke-bold` exits 0.

## Workflow follow-up

- Review and archive the change with the OpenSpec archive workflow once implementation and verification are complete and committed.
