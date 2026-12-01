# Tasks

## 1. Remove Adjacent Sponsr Metadata

- [x] 1.1 Recognize a standalone date-only publication block and adjacent numeric reading-duration block after a filename-derived title; add focused tests proving both are omitted while the exact `<h2>` and following article paragraph remain.
- [x] 1.2 Keep HTML, first-page text, full text, and Markdown aligned after metadata removal; verify regression assertions cover each representation and preserve unrelated article dates and duration mentions.

## 2. Cache and PDF Verification

- [x] 2.1 Increment the PDF extraction/cache revision and verify the cache fingerprint differs from the prior revision for the same source fingerprint.
- [x] 2.2 Run formatting and focused PDF processing tests, then extract the supplied “Корпоративная скотина” PDF and verify its exact title is the leading `<h2>`, the date and duration are absent, and the article body remains.
