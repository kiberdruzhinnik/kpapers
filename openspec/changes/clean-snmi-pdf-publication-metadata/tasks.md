# Tasks

## 1. Remove leading СНМИ publication timestamps

- [x] 1.1 Add a filename classifier for the exact `YYYY-MM-DD [skladchik.org].pdf` form and remove only a first-line standalone `DD.MM.YYYY HH:MM` timestamp from all extracted representations; verify matching, nonmatching, inline timestamp, and body-preservation cases with focused PDF-processing tests.
- [x] 1.2 Apply the filename-aware cleanup in both the manual extraction API and CLI processing paths, and advance the PDF processing revision; verify existing pipeline-revision assertions and cached-content refresh behavior.

## 2. Normalize filename-derived display titles

- [x] 2.1 Add shared filename-title normalization that strips the exact ` [skladchik.org]` suffix while retaining the date prefix and original stored filename; verify RSS item titles and filename-based HTML/Markdown fallback titles, while content-derived article headings remain unchanged.
