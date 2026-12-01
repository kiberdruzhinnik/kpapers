# Design

## Context

See proposal.md for the motivation and specs/pdf-ingestion/spec.md for the required output. PDF heading recognition currently assigns the first detected heading to `<h1>` and recognizes heading levels only through `<h3>`. Wrapped title lines are merged only when their extracted typography and spacing metadata match. Downstream article normalization also preserves or synthesizes `<h1>`, and Markdown conversion maps `<h1>` through `<h3>` while treating `<b>` as unrecognized markup. The PDF extraction cache key includes a pipeline revision, currently 39.

## Goals / Non-Goals

**Goals:**

- Reconstruct the complete supplied `[Новостной деск]` headline as one title heading, including when extracted style metadata varies across its visually continuous lines.
- Apply the `<h2>` / `<h3>` hierarchy consistently in extracted HTML, RSS normalization, and Markdown export.
- Represent deeper identified headings as bold paragraph content using `<b>`, while ordinary prose remains a paragraph.
- Ensure generated article HTML never contains `<h1>`, `<h4>`, or deeper heading tags.
- Invalidate old extraction cache entries by advancing the pipeline revision.

**Non-Goals:**

- Change PDF text extraction, paragraph reconstruction, or heading typography detection beyond title continuation and the required output hierarchy.
- Change RSS item titles, filenames, or publication metadata.
- Add support for arbitrary HTML heading depths.

## Decisions

### Treat the opening bracketed headline as a visual continuation run

Use the bracketed first headline line as a strong cue that the following visually adjacent, heading-sized lines may be title continuations, rather than requiring exact equality of every extracted style attribute. Keep the continuation run bounded by layout/typography breaks and clear non-title content such as the investment disclaimer or lead paragraph. Validate the rule against the supplied long headline and existing wrapped-title examples so continuation does not absorb the disclaimer or body.

Alternative considered: retain exact style matching and add a single-document filename override. That would not address the observed text-layer title structure generally and the filename contains only the short title fragment.

### Shift semantic heading output down one level and format deeper headings as bold paragraphs

Assign the document title to `<h2>` and the supported section level to `<h3>`. When heading cues identify a deeper level, output a paragraph with `<b>` instead of an unsupported heading element. Keep PDF-native bold styling represented by `<strong>`; `<b>` is specifically the requested format for deeper heading candidates.

Alternative considered: keep `<h1>` for titles and introduce `<h4>` for deeper sections. This conflicts with the requested heading-tag exclusions.

### Apply the heading contract at every article normalization boundary

Update normalization used by RSS and Markdown export so existing `<h1>` title markup becomes `<h2>`, section hierarchy remains below it, and filename-based fallback titles are also `<h2>`. Ensure all produced article HTML excludes `<h1>` and `<h4>` or deeper tags. Add `<b>` to accepted generated markup and convert it to Markdown bold syntax in export.

Alternative considered: change only the extractor. Cached or legacy HTML and filename fallback paths can still produce `<h1>`, so extraction-only changes would not uphold the output contract.

### Advance the extraction pipeline revision

Increment `EXTRACTION_PIPELINE_REVISION` when implementing the extraction and heading markup changes. The revision is part of the cache fingerprint, so an unchanged source PDF will be parsed again and its cached extracted text and HTML replaced after successful processing.

Alternative considered: leave the revision unchanged and rely on forced parsing. That would leave scheduled refreshes reusing old `<h1>` output for unchanged PDFs.

## Risks / Trade-offs

- [A broad title continuation rule could absorb a nearby subtitle or disclaimer] -> Bound merging using visual adjacency and heading-sized typography, and add regression coverage for the supplied document plus existing wrapped-title fixtures.
- [Changing heading tags affects consumers that rely on `<h1>` semantics] -> Apply the hierarchy consistently to RSS, exports, fallback titles, and allowed-tag validation; document the intentional contract change in the PDF ingestion spec.
- [Advancing the revision causes PDFs to be downloaded and extracted again] -> Use the existing cache invalidation path; unchanged documents are reprocessed as the planned rollout behavior.

## Migration Plan

1. Implement title continuation and the updated HTML heading/formatting rules.
2. Update RSS/Markdown normalization and accepted-tag handling, including `<b>` conversion.
3. Advance the PDF extraction pipeline revision so cached PDFs are reprocessed on refresh.
4. Rollback by reverting the implementation and revision change; the next refresh will use the reverted pipeline fingerprint and regenerate cached output.

## Open Questions

None.
