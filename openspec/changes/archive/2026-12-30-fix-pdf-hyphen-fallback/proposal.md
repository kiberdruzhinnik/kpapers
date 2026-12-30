# Proposal

## Why

PDF line-wrap reconstruction turns `18-` + `летняя` into `18летняя` (observed in `20250514 - Хрустальный дракон объясняет, почему СМИ вынуждены врать.pdf`). In `src/pdf/layout.rs`, `lexical_line_hyphen` returns `false` for stems that are not pure Cyrillic words (such as digit-ending stems like `18` or Latin stems like `PDF`), and `discretionary_line_hyphen` defines discretionary removal as `!lexical_line_hyphen(...)`. Unclassified hyphens therefore bypass the conservative fallback and get deleted.

## What Changes

- Remove a line-ending hyphen only when Russian lexical data positively confirms the joined word and rejects the hyphenated form; treat unclassified, non-Cyrillic, numeric, mixed-script, and dictionary-unavailable cases as hyphen-preserving.
- Preserve the hyphen and join the next line without whitespace for cases such as `18-` + `летняя` → `18-летняя` and `PDF-` + `файл` → `PDF-файл` across both visual lines on the same page and adjacent PDF pages, in extracted plain text and published HTML.
- Keep existing lexicon-confirmed discretionary dehyphenation (for example, `пристрасти-` + `лись` → `пристрастились`) unchanged.
- Bump `EXTRACTION_PIPELINE_REVISION` so cached extractions produced with the old classifier are recomputed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pdf-ingestion`: Tighten `Preserve lexical hyphens across visual line wraps` so unclassified or non-Russian line-ending hyphens are preserved rather than treated as discretionary.

## Impact

- `src/pdf/layout.rs`: hyphen classification predicates, line/page joining and run concatenation call sites, and unit/integration-style layout tests that currently assert hyphen removal for non-Russian fragments (for example, `frozen-` + `thawed`).
- `src/pdf/extract.rs`: `EXTRACTION_PIPELINE_REVISION` increment (currently `56`), which invalidates prior cached PDF text via `cache_fingerprint`.
- Published HTML, RSS, and downstream exports reflect corrected text on re-extraction; no API, schema, or dependency changes.
