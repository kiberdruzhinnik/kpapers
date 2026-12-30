# Canonical golden snapshots

These expected outputs are the Rust revision 59 baseline used by the migration's regression review. The native Go comparison test reads the baseline PDF snapshots under `testdata/baseline/pdf/` and writes a categorized Actions report with text and markup diffs plus image order and dimensions. Review the report before changing any expected output; there is no automatic golden-update command. Refactoring changes must leave these files untouched.

- `extraction/<fixture>/`: extracted text, first page, sanitized HTML, Markdown, promotion classification, and page count for each fixture PDF. Inline `data:image/...` payloads are stored as a SHA-256 digest and length so large images stay reviewable; any byte change still fails.
- `output/`: RSS XML and export ZIP bytes produced from a fixed database, clock, and ZIP timestamp.
