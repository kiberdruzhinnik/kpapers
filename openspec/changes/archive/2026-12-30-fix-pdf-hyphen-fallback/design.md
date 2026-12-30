# Design

## Context

All line-wrap hyphen decisions live in `src/pdf/layout.rs` and are shared by plain-text assembly (`pages_to_text`, around lines 824 and 838), styled-run concatenation for HTML (`push_line_separator` / `join_line_runs` around line 309), page-boundary continuation detection (`page_boundary_continues` around line 696), and paragraph-break suppression in `src/pdf/render.rs` (line 656).

Current predicates:

- `hyphenated_line_continuation(previous, next)` is true when `previous` ends with `-`, `‐`, or `‑` and `next` starts with a lowercase character or `lexical_line_hyphen` is true. Every call site treats a true result as "join without whitespace".
- `lexical_line_hyphen(previous, next)` actually means *preserve the hyphen* (it ends with `preserve_russian_hyphen(joined_is_word, hyphenated_is_word)`), but its early guard returns `false` whenever `left` or `right` is empty or not pure Cyrillic (`is_russian_word`). Only when the dictionary singleton fails to load does it return `true` on uncertainty.
- `discretionary_line_hyphen` is defined as `hyphenated_line_continuation(...) && !lexical_line_hyphen(...)`, so guard-rejected stems (`18`, `PDF`, mixed script, etc.) are classified as discretionary and stripped via `remove_line_ending_hyphen*` while still joining with zero whitespace.

The existing spec and the archived `russian-hyphen-reconstruction` change already intended the conservative rule: strip only on positive lexicon confirmation (`joined_is_word && !hyphenated_is_word`), otherwise preserve.

## Goals / Non-Goals

**Goals:**

- Make hyphen removal require positive Russian lexical confirmation, never absence of evidence.
- Keep one shared classification path used by plain text, HTML runs, and same-page and cross-page joins so outputs cannot diverge.
- Preserve existing `join-without-whitespace` behavior once a hyphen continuation is recognized, so a preserved hyphen produces `18-летняя`, not `18- летняя` or a line break.

**Non-Goals:**

- Expanding the bundled Hunspell dictionary, affix rules, or `data/russian-hunspell` resources.
- Changing generic non-hyphen line-break or paragraph-splitting rules.
- Stripping discretionary hyphens for non-Russian languages or numeric stems (e.g., turning `frozen-` + `thawed` into `froenthawed` is explicitly abandoned in favor of `frozen-thawed`).

## Decisions

### 1. Express removal as a positive predicate instead of negating `lexical_line_hyphen`

Introduce a single positive check for discretionary removal (or return a small decision enum / explicit boolean from one classifier): a line-ending hyphen is removed **only if**:

1. `hyphenated_line_continuation(previous, next)` is true;
2. both fragments before the hyphen and at the start of the next line are non-empty and pass `is_russian_word`;
3. the bundled dictionary loads and `check(joined)` is true and `check(hyphenated)` is false.

All guard failures (empty stem, non-Cyrillic characters, digits, dictionary unavailable, lexicon mismatch, or ambiguity) resolve to preserve. Replace `discretionary_line_hyphen = !lexical_line_hyphen` with this positive definition and derive the preserve decision from the same classifier (or make `lexical_line_hyphen` return `true` whenever removal is not positively confirmed, keeping the name's preserve polarity consistent). Consolidating avoids a future polarity inversion where two different functions disagree on guard paths.

Alternative considered: only changing the `left.is_empty() || ...` guard in `lexical_line_hyphen` to `return true`. That fixes the named guard but keeps a fragile double negation between `lexical_line_hyphen` and `discretionary_line_hyphen` and still relies on every future early return remembering the inverted polarity. Centralizing the positive removal condition is clearer and harder to regress.

### 2. Reuse the existing no-space continuation branch

No changes are needed in `pages_to_text`, `remove_line_ending_hyphen*`, or `render.rs` paragraph logic: once `discretionary_line_hyphen` returns `false` for `18-` / `летняя`, the `hyphenated_line_continuation` branch already skips both separator insertion and hyphen removal, leaving `18-` + `летняя` → `18-летняя` (and `PDF-` + `файл` → `PDF-файл`). Preserve non-Cyrillic join behavior for uppercase continuations via the existing `lexical_line_hyphen` arm so lexical Cyrillic compounds such as `Украина-` / `Россия` continue to work.

### 3. Update tests that encoded the buggy fallback and cover all paths

- In `src/pdf/layout.rs` tests (`russian_lexicon_classifies_only_confirmed_discretionary_hyphens`, around lines 1850–1865), change `discretionary_line_hyphen("frozen-", "thawed")` and mixed-script expectations to assert preservation, and assert preservation for `("18-", "летняя")` and `("PDF-", "файл")`.
- Add end-to-end assertions through `finalize_pages` (checking both `full_text` and `html`) and `pages_to_text` / `lines_to_html` covering same-page visual lines and adjacent-page boundaries for:
  - `18-` + `летняя` → `18-летняя` (and dash variants `‐`/`‑` if already supported by `remove_line_ending_hyphen`/`hyphenated_line_continuation`);
  - `PDF-` + `файл` → `PDF-файл`;
  - unrecognized Cyrillic pair retaining `-`;
  - positive controls `пристрасти-` + `лись` → `пристрастились` and `во-` + `вторых` → `во-вторых` still passing.

### 4. Bump extraction cache revision

Increment `EXTRACTION_PIPELINE_REVISION` in `src/pdf/extract.rs` from `56` to `57` and verify `cache_fingerprint` embeds the new `pdf-text-v57` prefix so cached articles from prior revisions are not served with stale hyphenation.

## Risks / Trade-offs

- [Genuine discretionary hyphenation of non-Russian words (for example, English words broken at line end) now keeps the hyphen rather than concatenating letters] → Accepted: concatenating unverified letters produces corrupted tokens such as `froenthawed` or `18летняя`; the spec explicitly mandates conservative preservation when lexical data cannot confirm removal.
- [Lexicon omits a legitimate Russian inflected form, leaving a hyphen in a wrapped word] → Existing conservative fallback already accepts this trade-off; lexical coverage can be improved later through dictionary data rather than heuristic stripping.
- [Other cached PDF text also changes on re-extraction under revision 57] → Expected and desirable: the classifier fix applies uniformly; only extraction results change, with no database migration or schema change.

## Migration Plan

1. Ship the classifier change together with `EXTRACTION_PIPELINE_REVISION = 57`.
2. Existing cache entries keyed by older `pdf-text-v*` revisions are naturally bypassed on subsequent extraction/refresh; no manual cache purge is required.
3. Rollback by reverting the classifier commit and restoring the prior revision constant.
