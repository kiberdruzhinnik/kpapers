# Tasks

## 1. Remove the leading timestamp from parsed content

- [x] 1.1 Update СНМИ cleanup to remove a standalone leading timestamp when parsed as a heading or paragraph, and add regression coverage for both supplied PDFs; verify parsed text, HTML, and Markdown keep the article title, subtitle, and body while omitting the timestamp.
- [x] 1.2 Retain regression coverage for timestamps inside article content and PDFs outside the СНМИ filename pattern; verify those timestamps remain unchanged.
- [x] 1.3 Add a pipeline-level regression test for recognized Skladchik boundary advertisement pages; verify first and final ad pages are removed while article text remains.

## 2. Refresh affected cached content

- [x] 2.1 Invalidate cached output through the existing processing revision mechanism when required; verify a refresh reprocesses an unchanged source PDF and replaces cached content without the leading timestamp.
- [x] 2.2 Verify the RSS item title for `2026-12-04 [skladchik.org].pdf` remains `2026-12-04` after content cleanup.
