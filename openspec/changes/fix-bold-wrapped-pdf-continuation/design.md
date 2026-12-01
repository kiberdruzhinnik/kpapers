# Design

## Context

See proposal.md for the observed failures. In `src/pdf_processing.rs`, heading candidates are selected for each line before HTML paragraph grouping. A candidate line flushes any open paragraph and is rendered as a heading or bold paragraph. The current within-page continuation logic is primarily used to decide whether a large vertical gap splits a paragraph; it does not prevent a line from being classified as a heading in the first place. Existing page-boundary quote continuation checks require lowercase text after the opening quote, so they reject an uppercase continuation such as `«Сверчок»`.

## Goals / Non-Goals

**Goals:**

- Let strong prose-continuation evidence override a false standalone-heading classification.
- Keep paragraph decisions consistent between HTML and extracted plain text.
- Join a compatible uppercase quoted continuation across a page boundary.
- Avoid introducing heading-induced bold while preserving actual inline emphasis from the source.
- Regenerate cached content when observable extracted output changes.
- Omit the distinctive Skladchik inline banner without filtering other article figures.

**Non-Goals:**

- General natural-language sentence parsing or broad heading-recognition redesign.
- Changing the document's actual headings, title hierarchy, or unrelated formatting rules.
- Checking the supplied PDF into the repository.

## Decisions

### Resolve continuation before promoting a line to a heading

Treat an adjacent line as a likely prose continuation when it begins lowercase, the preceding line does not end a sentence, and typography and horizontal position are compatible. Use this evidence when deciding whether a line can be promoted as a heading, not only after heading classification during paragraph assembly. For large vertical gaps, retain the existing gap safeguard and require layout compatibility before joining. A confirmed continuation remains part of the current paragraph and cannot receive block-level heading formatting. Inline emphasis remains governed by the PDF run styling rules.

Alternative considered: change only the paragraph-gap threshold. That cannot fix the observed bold block because heading classification happens first and independently flushes the paragraph. General NLP parsing is broader and less predictable than using the available line and layout evidence.

### Recognize uppercase opening quotes at page boundaries

Extend the page-boundary continuation evidence to accept an opening quotation mark followed by an uppercase word when the previous page ends mid-sentence and typography, inline style, and alignment are compatible. Preserve source run styling on both sides of the boundary. Do not join after sentence-ending punctuation or when layout is incompatible.

Alternative considered: permit every uppercase page-start line to continue prior text. That risks merging distinct paragraphs and headings; limiting the rule to an unfinished sentence followed by an opening quote keeps the cue specific.

### Keep the boundary decision shared across output forms

Use the same continuation result when building published HTML and extracted plain text, so both outputs preserve the sentence consistently. Do not alter unrelated page-boundary behavior except where it shares the false-heading continuation condition.

Alternative considered: patch only HTML rendering. That would leave the cached extracted text with a line or paragraph break where the HTML joins the sentence.

### Use focused regressions without retaining the source document

Add synthetic line-level coverage for an unfinished line followed by a lowercase continuation that has heading-like extracted metadata, and for an unfinished page-ending sentence followed by an uppercase quoted continuation with source bold styling. Add counterexamples proving that a capitalized standalone heading and a completed sentence followed by a new paragraph remain separate. Verify both HTML and plain-text outputs. Keep the attached PDFs out of the repository.

Alternative considered: commit the attachment as a permanent fixture. A synthetic fixture can test the relevant line metadata and avoids adding an external publication PDF to the codebase.

### Advance the extraction revision when output changes

If the implementation changes cached plain text or HTML for unchanged source files, increment `EXTRACTION_PIPELINE_REVISION`. This ensures scheduled refreshes replace previously cached false-bold blocks.

Alternative considered: rely on manual forced parsing. That would leave unchanged documents serving stale formatting until an operator intervenes.

### Filter the inline Skladchik banner by visual signature

Classify decoded raster images using a narrow combination of banner proportions and color distribution: a very wide aspect ratio, substantial orange wordmark pixels, and the dark/transparent plus multicolor mark pattern. Omit only images meeting the combined signature before generating inline HTML. Keep the classifier independent of page position so it catches the logo embedded between article paragraphs. Test both a representative synthetic logo and nonmatching article imagery.

Alternative considered: discard every wide image or every image on a page containing `skladchik.ORG`. Those rules would suppress unrelated charts or article content and are broader than the observed banner.

## Risks / Trade-offs

- [Lowercase headings or intentionally emphasized prose can resemble continuations] → Require unfinished preceding text plus compatible typography and alignment; retain independent heading behavior when continuation evidence is absent.
- [Overriding a heading candidate could erase source emphasis] → Suppress only block-level heading styling and continue to honor inline run emphasis.
- [Reprocessing cached PDFs adds refresh work] → Advance the pipeline revision only when observable extraction output changes.

## Migration Plan

1. Implement continuation-aware heading eligibility and shared paragraph grouping.
2. Add focused regression cases for the supplied sentence shape and non-continuation boundaries.
3. If output changes, increment the extraction pipeline revision so cached PDFs are reprocessed on refresh.
4. Roll back by restoring the prior classifier and revision; the prior pipeline fingerprint will be used again.
