# Tasks

## 1. Page-boundary continuation behavior

- [x] 1.1 Extend page-boundary continuation detection to recognize a leading em dash after unfinished prose while retaining existing style and layout checks; verify with focused tests that the dash-led continuation joins in plain text and HTML.
- [x] 1.2 Add a regression test for a completed sentence followed by a new em-dash paragraph at a page boundary; verify the paragraphs remain separate.
- [x] 1.3 Run the PDF processing test suite and confirm existing page-boundary continuation and paragraph-separation cases still pass.
