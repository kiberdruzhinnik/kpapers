# Design

## Context

See proposal.md for motivation. `lines_and_images_to_html` currently infers quote membership from line indentation and emits images as standalone blocks. The source PDF encodes the orange quote rule as filled vector paths; indentation alone misses paragraphs that belong to the same rule-marked passage.

## Goals / Non-Goals

**Goals:**
- Use the orange vector rule as the quote boundary signal and include all content between the first and last marked text segments.
- Keep quote membership continuous across paragraphs, positioned images, and page boundaries.
- Preserve the existing reading order and image markup.
- Close the quote when the following text returns to ordinary body alignment.

**Non-Goals:**
- Changing how images are extracted, filtered, or positioned.
- Classifying every PDF quotation style or adding OCR/color analysis for scanned documents.

## Decisions

- Treat a visually continuous orange-rule passage as a quote span over the ordered page content. Represent image blocks as content inside that span rather than as quote terminators; the renderer can then emit the image between quoted paragraphs while maintaining one blockquote.
- Detect narrow vertical filled paths matching the orange rule color and associate overlapping text lines with those markers.
- Group nearby rule-marked segments into a single quote span, including intervening text and images. Limit grouping to small gaps between marker runs so separate quotations remain distinct.
- Treat the first and last marked segments as the span boundaries. This includes unmarked paragraphs inside the visual quote while keeping prose after the final marker outside.

Alternative considered: infer quote membership only from indentation. The supplied PDF's ordinary-aligned paragraphs are still enclosed by the orange rule, so that approach excludes required content.

## Risks / Trade-offs

- [Other orange vertical graphics may resemble quote rules] -> Require a narrow vertical shape, the detected orange color, and overlap with adjacent text lines.
- [Nearby separate quotations may be joined] -> Bound grouping by the intervening text gap and verify that ordinary text after the final marker closes the span.
