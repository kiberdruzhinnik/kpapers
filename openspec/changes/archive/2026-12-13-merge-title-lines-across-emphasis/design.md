# Design

## Context

The PDF renderer groups title lines before selecting heading levels. The current grouping logic accepts differing styles only for titles beginning with `[`. See proposal.md for the motivating example and specs/pdf-ingestion/spec.md for the required behavior.

## Goals / Non-Goals

**Goals:**
- Recognize emphasis-only changes as compatible when joining visually continuous title lines.
- Keep each source run's bold and italic attributes so the combined heading retains inline emphasis.
- Preserve existing layout and size checks that distinguish a wrapped title from a new block.

**Non-Goals:**
- Joining lines across a clear paragraph gap or substantial typography change.
- Changing heading levels, lead paragraph detection, or emphasis rendering.

## Decisions

- Relax style compatibility for wrapped title continuation when the line geometry and relative sizing still support a single title. Keep source run styling intact during the join. This addresses the observed failure without making line joining depend on one filename convention.
- Add a regression case with a normal-weight title line, a bold continuation, and a separate lead. Assert that the title is one `<h2>`, the emphasized word remains emphasized, and the lead is a separate paragraph.
- Keep the existing narrow compatibility checks for non-title lines; do not broaden heading joining to arbitrary prose or section headings in this change.

## Risks / Trade-offs

- [Risk] Allowing mixed emphasis could join a neighboring block that is not part of the title → Continue requiring compatible size, alignment, and line spacing, and cover the lead boundary in regression coverage.
