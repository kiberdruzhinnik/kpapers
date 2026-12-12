# Tasks

## 1. Preserve quote spans through positioned images

- [x] 1.1 Update PDF HTML block construction and rendering so a positioned image remains between text segments in one quote span; add a regression test that verifies the rendered order and blockquote markup.

## 2. Preserve quote spans across pages and close them at the body boundary

- [x] 2.1 Detect orange vector quote rules and mark the full content span from its first to last marker across paragraphs, images, and pages; bump the extraction pipeline revision and verify the Goldman Sachs passage boundaries plus ordinary text after the quote.
