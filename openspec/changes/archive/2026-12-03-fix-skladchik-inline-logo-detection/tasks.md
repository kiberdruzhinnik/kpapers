# Tasks

## 1. Recognize the supplied inline banner variant

- [x] 1.1 Update Skladchik banner recognition to accept the supplied light or masked background while retaining the geometry, orange wordmark, and multicolor mark checks; add regression coverage for the supplied image representation and verify the focused PDF image tests pass.
- [x] 1.2 Verify an unrelated wide image remains eligible and surrounding prose remains in order when the banner is omitted; verify the relevant extraction and HTML tests pass.

## 2. Invalidate cached extraction

- [x] 2.1 Increment the PDF extraction pipeline revision and verify unchanged source files are reprocessed under the new revision using the existing cache invalidation coverage.
