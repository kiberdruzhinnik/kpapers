# Tasks

## 1. Reconstruct titles and apply the PDF heading hierarchy

- [x] 1.1 Update wrapped-title continuation detection to join visually continuous bracketed headline lines despite minor extracted style differences, and verify the supplied `[Новостной деск]` headline is emitted once as a complete `<h2>` without absorbing its disclaimer or lead.
- [x] 1.2 Render document titles as `<h2>`, section headings as `<h3>`, and deeper recognized headings as `<p><b>...</b></p>`; add regression coverage proving ordinary prose remains paragraphs and generated PDF HTML has no `<h1>`, `<h4>`, or deeper heading tags.
- [x] 1.3 Update filename-recovered Sponsr titles and PDF heading regression expectations to use `<h2>`, and verify existing article-body, disclaimer, quote, and section formatting remains intact.
- [x] 1.4 Increment `EXTRACTION_PIPELINE_REVISION` and verify the cache fingerprint changes and unchanged source PDFs no longer reuse content produced by the previous revision.

## 2. Enforce heading output in exports

- [x] 2.1 Update article normalization for RSS and Markdown export so existing and fallback titles use `<h2>`, no banned heading tags remain, and section levels retain the `<h2>` / `<h3>` hierarchy; add regression coverage for legacy `<h1>` input and fallback filenames.
- [x] 2.2 Add `<b>` to accepted article markup and preserve it as Markdown bold in exported content; verify the generated HTML allowlist and Markdown output include the deeper heading text without literal `<b>` tags.

## 3. Verify end-to-end output

- [x] 3.1 Run the focused PDF extraction, RSS, and Markdown export checks and verify the supplied wrapped headline, heading hierarchy, disclaimer boundaries, cache refresh, and no-`<h1>` contract across generated article output.
