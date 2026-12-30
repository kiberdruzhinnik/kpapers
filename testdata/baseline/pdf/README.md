# Golden snapshots

Committed expected outputs for the regression harness. Tests compare current output byte-for-byte with these files through `tests/support/mod.rs`.

- `extraction/<fixture>/`: extracted text, first page, sanitized HTML, Markdown, promotion classification, and page count for each fixture PDF. Inline `data:image/...` payloads are stored as a SHA-256 digest and length so large images stay reviewable; any byte change still fails.
- `output/`: RSS XML and export ZIP bytes produced from a fixed database, clock, and ZIP timestamp.

Run `UPDATE_GOLDEN=1 cargo test` only for an intentional output change, and review every golden diff in the pull request. Refactoring changes must leave these files untouched.
