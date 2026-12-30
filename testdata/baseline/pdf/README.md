# Rust revision 59 PDF baseline snapshots

These expected PDF outputs were captured from the Rust `pdf-text-v59` pipeline. The native Go comparison test reads them and writes a categorized Actions report with text and markup diffs plus image order and dimensions. Review that report before changing canonical outputs; there is no automatic golden-update command.

- `extraction/<fixture>/`: extracted text, first page, sanitized HTML, Markdown, promotion classification, and page count for each fixture PDF. Inline `data:image/...` payloads are stored as a SHA-256 digest and length so large images stay reviewable; any byte change still fails.
- `output/`: RSS XML and export ZIP bytes produced from a fixed database, clock, and ZIP timestamp.
