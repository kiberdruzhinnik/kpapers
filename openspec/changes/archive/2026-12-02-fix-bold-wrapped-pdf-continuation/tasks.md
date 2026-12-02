# Tasks

## 1. Preserve prose continuations during heading detection

- [x] 1.1 Add shared continuation checks for unfinished prose followed by a compatible lowercase line and an uppercase quoted continuation across adjacent pages; verify both output forms keep each sentence continuous.
- [x] 1.2 Apply continuation evidence before block-level heading promotion, preserving genuine inline emphasis; verify a capitalized standalone heading and a completed sentence followed by a new paragraph retain their existing block formatting.
- [x] 1.3 Add regression coverage for compatible and incompatible continuation styling/layout, including heading-like extracted styling and a bold quoted page continuation; verify false heading emphasis is suppressed while genuine inline bold is preserved.
- [x] 1.4 Omit the distinctive inline Skladchik banner using a narrow visual signature; verify a representative banner is filtered, unrelated article imagery remains, and surrounding text is preserved.

## 2. Refresh cached extraction output

- [x] 2.1 Increment `EXTRACTION_PIPELINE_REVISION` if the new behavior changes cached text or HTML; verify the cache fingerprint differs from the previous revision and unchanged PDFs are eligible for reprocessing.
- [x] 2.2 Verify the focused PDF processing, RSS rendering, and Markdown export checks preserve paragraph continuity and normal styling without changing unrelated headings or inline emphasis.
- [x] 2.3 Increment `EXTRACTION_PIPELINE_REVISION` for the inline-image filtering behavior and verify unchanged cached PDFs become eligible for reprocessing.
