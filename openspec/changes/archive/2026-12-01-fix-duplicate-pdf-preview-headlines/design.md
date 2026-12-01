# Design

## Context

See [proposal.md](proposal.md) for the problem statement. PDF processing already recovers filename-based titles and reconstructs wrapped headings. In the affected documents, the first heading is a short preview and a later paragraph expands it into the article's full headline; one file also places timestamp and reading-duration blocks between them. The updated behavior is specified in [specs/pdf-ingestion/spec.md](specs/pdf-ingestion/spec.md).

## Goals / Non-Goals

**Goals:**

- Recover a full headline only when its normalized leading text clearly matches and extends the filename preview.
- Remove only the duplicate preview and recognized publication metadata in the title preamble.
- Keep the full headline as the first `<h2>` and rebase extracted text consistently with published HTML.

**Non-Goals:**

- Infer titles from arbitrary body paragraphs or alter title recovery where no clear extension exists.
- Change the supported HTML heading hierarchy or remove article disclaimers/body content.

## Decisions

- Apply expanded-title recovery in the existing filename-title repair stage, after document blocks have been classified. This stage already has both the filename title and leading HTML blocks available. An earlier text-extraction change would needlessly affect PDF layout reconstruction.
- Normalize whitespace and compare the candidate's prefix with the filename preview, requiring a separator and additional non-whitespace title text after the preview. Consider only leading article blocks after the preview; do not search the body for a matching sentence. A generic later paragraph is not sufficient evidence for a title.
- Permit known publication chrome between the preview and candidate, specifically date/time and reading-duration blocks, and omit those blocks only when the expanded candidate is accepted. Keep unrelated blocks and preserve existing behavior when no candidate qualifies.
- Promote the complete candidate to the sole leading `<h2>`, remove the short preview heading, and update first-page and full-text representations from the same corrected block sequence. This avoids HTML and extracted-text title divergence.
- Extend regression coverage with the four supplied PDFs and retain the existing example snapshots. Alternatives considered: treating the short title as a section heading (leaves the actual headline in prose) or promoting the next paragraph unconditionally (risks converting body copy into a title).

## Risks / Trade-offs

- [Overly permissive prefix matching could promote a body paragraph] → Require a normalized full preview prefix, a title separator, and candidate position immediately after only recognized metadata.
- [Metadata formats vary] → Restrict omission to recognized timestamp and reading-duration forms; leave unknown blocks intact.
- [Text representations can drift after block removal] → Derive HTML, first-page text, and full text from the same repaired content and cover them in focused regression checks.

## Migration Plan

No persisted data migration is needed. Increment the PDF extraction/cache revision as required by the existing cache contract so unchanged source PDFs are reprocessed. Rollback consists of reverting the extraction change and its revision update; cached content will be refreshed under the restored revision on the next processing cycle.
