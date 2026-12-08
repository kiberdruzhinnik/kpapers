# Tasks

## 1. Boundary-page content ownership and ad removal

- [x] 1.1 Add the supplied PDF or a reduced equivalent as a regression fixture; assert extracted page ownership, article reading order, and the current promotional text/image leak with a focused PDF extraction test.
- [x] 1.2 Correct page-level text and image association or add a narrowly scoped fallback for the misplaced Skladchik page; verify the promotional footer, Club copy, QR code, and ad artwork are absent while the article text and chat illustration remain in extracted text, HTML, and Markdown.

## 2. Printed page-label sequence

- [x] 2.1 Add regression cases where a recognized promotional page occurs between extracted article pages and labels appear after page content; verify matching labels are removed and article numbers remain.
- [x] 2.2 Remove recognized promotional pages before matching labels to content-page positions; run focused extraction tests and verify labels `4` through `8` are absent from the supplied PDF output.

## 3. Quote formatting and cache compatibility

- [x] 3.1 Use a page-local or article-local body alignment baseline for quote detection; verify the supplied article is not wrapped in `<blockquote>` while the existing indented notice regression remains a blockquote.
- [x] 3.2 Bump the PDF extraction pipeline revision and verify cache-fingerprint tests require unchanged source PDFs to be reprocessed under the new revision.

## 4. Integration verification

- [x] 4.1 Run the PDF processing and feed extraction regression suites; verify corrected HTML and Markdown preserve article reading order and omit promotional-page content, printed page labels, and false blockquote markup.
