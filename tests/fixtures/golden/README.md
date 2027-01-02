# Canonical golden snapshots

These canonical expected outputs represent Go `pdf-text-v62` extraction and output behavior. The original Rust `pdf-text-v59` extraction snapshots remain under `testdata/baseline/pdf/` for the migration comparison report. Compare and inspect report diffs before accepting changes; use `UPDATE_GOLDEN=1` only for intentional, reviewed output changes.

- `extraction/<fixture>/`: extracted text, first page, sanitized HTML, Markdown, promotion classification, and page count for each fixture PDF. Inline `data:image/...` payloads are stored as their full base64 data URI, so every image byte remains covered by the golden comparison.
- `output/`: RSS XML and ZIP member order, names, and uncompressed contents produced from a fixed database and clock. ZIP goldens compare member content after decompression because Rust and Go can emit different DEFLATE bytes; Go export determinism is checked separately.
