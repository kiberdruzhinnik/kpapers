# Tasks

## 1. Recover Expanded Headlines

- [x] 1.1 Detect a leading headline that clearly extends the filename preview, remove its duplicate preview and recognized intervening publication metadata, and verify focused `pdf_processing` unit tests cover matching and non-matching candidates.
- [x] 1.2 Keep HTML, first-page text, and full-text output aligned after title recovery, and verify regression assertions cover all four supplied PDFs including the one-digit-hour timestamp.
- [x] 1.3 Update the affected PDF extraction Markdown examples so each shows the full headline once as the first `##` heading, and verify `cargo test --test pdf_image_examples` passes.

## 2. Cache and Integration Verification

- [x] 2.1 Update the extraction/cache revision for the changed output and verify the revision participates in cache invalidation for unchanged source files.
- [x] 2.2 Run formatting and focused PDF processing tests, then verify the four downloaded PDFs produce one complete leading `<h2>` with no duplicate preview or intervening publication metadata.
