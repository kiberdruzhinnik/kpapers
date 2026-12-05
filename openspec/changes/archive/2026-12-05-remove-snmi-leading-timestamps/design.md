# Design

## Context

See `proposal.md` for the observed examples and desired output. The refresh path extracts a PDF, applies the СНМИ cleanup, normalizes article headings, and then stores the processed HTML and text in the content cache. Cache reuse depends on the extraction pipeline revision, so previously processed entries can continue to display old content until they are refreshed or their cache revision becomes stale.

## Goals / Non-Goals

**Goals:**
- Ensure a leading СНМИ date/time is removed from parsed text and rendered content even when the extractor represents it as a heading.
- Ensure affected cached entries are eligible for reprocessing after the behavior changes.
- Preserve filename-derived RSS item titles.

**Non-Goals:**
- Remove dates or times from article titles or body paragraphs.
- Change filename generation, publication-date ordering, or RSS item title formatting.
- Apply the cleanup to files outside the existing СНМИ filename pattern.

## Decisions

- Apply cleanup to the parsed content structure before heading normalization and caching. Match the leading timestamp by its text after removing supported markup, so it is handled consistently whether extraction represented it as a paragraph or heading. Do not remove matching dates later in the article.
- Add regression coverage for both provided PDFs, including their timestamp heading, article title, subtitle, and opening body. Retain coverage for timestamps in article content and non-SНМИ filenames.
- Invalidate stale processed content through the existing extraction pipeline revision mechanism when needed. This lets normal refresh behavior replace cached HTML without changing filename or RSS title generation.
- Keep filename and RSS item title generation as-is; they are independent of the article-content cleanup and already derive the visible title from the filename date.

## Risks / Trade-offs

- [A broader timestamp match could remove legitimate article content] → Restrict matching to the first non-empty parsed content block and the existing СНМИ filename pattern; require a standalone valid date/time value.
- [Previously cached content may continue to show the timestamp] → Ensure the changed processing revision makes affected cache entries stale and verify the normal refresh path reprocesses them.

## Migration Plan

No data migration is required. Bump the processing revision if the implementation changes cached output, then let the existing refresh flow reprocess affected documents. A forced parse remains available for immediate individual refreshes.
