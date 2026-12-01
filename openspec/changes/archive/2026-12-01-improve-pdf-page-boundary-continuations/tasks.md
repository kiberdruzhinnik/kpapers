# Tasks

## 1. Capture the page-boundary regressions

- [x] 1.1 Record the parser's actual text, font size, style, and horizontal position for the three reported page breaks, and add focused regression fixtures using those properties; verify the quote fixtures reproduce the paragraph break and fresh extraction already joins the parenthetical case while its unchanged cache revision can leave old output stale.
- [x] 1.2 Add negative page-boundary coverage for a completed sentence followed by a new quoted paragraph; verify the fixture preserves two paragraphs.

## 2. Correct page-boundary continuation handling

- [x] 2.1 Share conservative text continuation evidence between within-page and page-boundary decisions so unfinished prose followed by a lowercase opening-quote continuation joins across pages; verify both quoted PDF cases pass in extracted text and HTML while the negative case remains split.
- [x] 2.2 Verify the uppercase parenthetical continuation with the actual extracted line properties and retain its compatible layout safeguards; confirm extracted text and HTML join it without regressing completed paragraph boundaries.
- [x] 2.3 Increment the PDF extraction pipeline revision and verify the cache fingerprint changes for the new revision.

## 3. Verify extraction behavior

- [x] 3.1 Run formatting and focused PDF processing tests, then verify all reported page-boundary cases pass in both extracted text and published HTML.
