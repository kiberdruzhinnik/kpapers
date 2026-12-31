# Proposal

## Why

User-submitted ABBYY FineReader OCR PDFs surfaced PDF extraction defects visible in the RSS feed (Read You):

- A line ending `— Мир может быть непознаваем, но быть при этом вполне материален? -` (italic) is merged into the next non-italic paragraph `но, если будем...` with no paragraph break and no space (`материален?-но` on current HEAD, or `материален?но` on pre-PR-#82 builds).
- Runs rendered as fill-and-stroke text (`Tr` mode 2/6) on a light font face (`Calibri-Light`, `2 Tr` + `0.42857 w` at 15 pt) are visually bold in the source PDF but emitted without `<strong>` on current HEAD, losing bold spans such as `свой нынешний труд с собственным трудом 30-` and `1) что такое материя-то — мы уж точно познали`.

The numeric-hyphen loss (`30летней` instead of `30-летней`) seen in the same screenshots was already fixed by PR #82 and is verified present on current HEAD; this change keeps that behavior covered and addresses the two remaining defects.

## What Changes

- Restrict line-hyphen continuation classification so a trailing line hyphen counts as a word hyphenation break only when the last non-space character before it is alphanumeric (letter or digit). Standalone trailing hyphens/dashes after punctuation or a space (for example `? -`) follow normal line and paragraph joining rules instead of suppressing paragraph breaks and suppressing separator whitespace.
- Recognize fill-and-stroke text runs (`RenderMode` 2 or 6) on non-bold font faces as bold during character-to-word/run layout construction so per-character and per-run bold splits are preserved in extracted text, HTML (`<strong>`), Markdown (`**...**`), and emphasis-aware continuation predicates.
- Bump the PDF extraction pipeline revision and cache fingerprint (`pdf-text-v61`) so previously cached HTML, plain text, and Markdown are recomputed.
- Add focused unit and native integration regression tests with both supplied PDFs as fixtures.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Modify `Preserve lexical hyphens across visual line wraps` so dash-like trailing hyphens after punctuation/spaces are not treated as word hyphenation and do not force paragraph merging; add `Preserve fill-and-stroke PDF emphasis on non-bold font faces` so fill-and-stroke (`render_mode` 2/6) runs on non-bold font faces are emitted with `<strong>`.

## Impact

- `internal/pdf/hunspell.go`: `hyphenatedLineContinuation` and related hyphen-fragment predicates.
- `internal/pdf/bridge_layout.go`: `buildWord` character `FontWeight` assignment from `TextChar.RenderMode` plus font-metadata style.
- `internal/pdf/extract.go` and cache fingerprint tests: bump `extractionPipelineRevision` and `CacheFingerprint` from `v60` to `v61` (invalidates cached `ExtractedText`, `SanitizedHTML` for RSS, and Markdown exports on next extraction).
- `tests/fixtures/`: two small user-supplied ABBYY OCR PDF fixtures (~470 KB and ~230 KB) for native regression tests; pure-Go unit tests cover run/hyphen logic without native linking.
- Downstream outputs (stored HTML, RSS `content:encoded`, Markdown ZIP exports, CLI Markdown) change only for PDFs whose lines or fill-and-stroke runs match the corrected rules. Existing `18-летняя` / `во-вторых` hyphen-preservation behavior and discretionary `пристрасти-лись` rejoining remain unchanged.
