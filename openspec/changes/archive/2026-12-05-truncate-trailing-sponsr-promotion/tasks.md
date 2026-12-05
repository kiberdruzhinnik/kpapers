# Tasks

## 1. Detect trailing navigation and truncate PDF content

- [x] 1.1 Extend trailing Sponsr cleanup to recognize a standalone “Пропуск на новостной деск” marker near the PDF end, require its teaser-and-date signature, truncate its page and all later pages only when article prose does not resume, and verify with regressions for both supplied layouts plus a marker followed by article prose.
- [x] 1.2 Keep positioned images in sync with the text cutoff, including images after the marker on the same page and images on later pages; verify extracted text, HTML, and Markdown omit the same end matter while preserving earlier article images.
- [x] 1.3 Reject the cutoff when ordinary body-sized article prose appears after teaser titles even if a date follows, while still removing recognized Skladchik promo copy; verify both orderings with regressions.

## 2. Reprocess cached PDF extractions

- [x] 2.1 Advance the PDF extraction pipeline revision and update cache fingerprint expectations; verify unchanged source PDFs receive a new extraction key and existing cache invalidation coverage passes.
