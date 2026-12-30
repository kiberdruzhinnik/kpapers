use pdf_oxide::{PdfDocument, object::Object};

use super::ExtractedText;
use super::images::{ImageBudget, extract_pdf_page_images, extract_vector_page_images};
use super::layout::{
    PositionedImage, StyledLine, expand_quote_spans, is_orange_quote_rule,
    mark_lines_with_quote_rules, pages_to_text, strip_page_labels_by_content_position,
    text_lines_to_styled_lines,
};
use super::render::{html_to_markdown, lines_and_images_to_html, normalize_text};
use super::site::crimsonanalytics::strip_crimsonanalytics_preamble;
use super::site::newsdesk::strip_trailing_sponsr_navigation;
use super::site::skladchik::remove_skladchik_ad_pages;
use super::site::sponsr::{strip_sponsr_branding, strip_sponsr_preamble};

pub(super) const EXTRACTION_PIPELINE_REVISION: u32 = 59;

pub fn cache_fingerprint(source_fingerprint: &str) -> String {
    format!("pdf-text-v{EXTRACTION_PIPELINE_REVISION}:pdf_oxide:{source_fingerprint}")
}

pub fn extract_pdf(bytes: &[u8], maximum_bytes: usize) -> Result<ExtractedText, String> {
    if bytes.len() > maximum_bytes {
        return Err("PDF exceeds configured size limit".into());
    }
    if !bytes.starts_with(b"%PDF-") {
        return Err("source is not a PDF file".into());
    }

    let document = PdfDocument::from_bytes(bytes.to_vec())
        .map_err(|error| format!("PDF document load failed: {error}"))?;
    validate_page_tree_root(&document)?;
    let page_count = document
        .page_count()
        .map_err(|error| format!("PDF page count failed: {error}"))?;
    if page_count == 0 {
        return Err("PDF contains no pages".into());
    }

    let mut pages = Vec::with_capacity(page_count);
    let mut page_images = Vec::with_capacity(page_count);
    let mut budget = ImageBudget::default();
    for page_index in 0..page_count {
        let (lines, images) = extract_pdf_page(&document, page_index, &mut budget)?;
        pages.push(lines);
        page_images.push(images);
    }

    if let Some(order) = encrypted_page_order(&document, page_count) {
        let mut extracted: Vec<_> = pages.into_iter().zip(page_images).map(Some).collect();
        (pages, page_images) = order
            .into_iter()
            .filter_map(|index| extracted[index].take())
            .unzip();
    }
    finalize_pages_with_images(pages, page_images, page_count)
}

fn encrypted_page_order(document: &PdfDocument, page_count: usize) -> Option<Vec<usize>> {
    if !document.is_encrypted() {
        return None;
    }
    let catalog = document.catalog().ok()?;
    let root = document
        .resolve_object(catalog.as_dict()?.get("Pages")?)
        .ok()?;
    let root = root.as_dict()?;
    let kids = root.get("Kids")?;
    kids.as_reference()?;
    let kids = document.resolve_object(kids).ok()?;
    let count = document
        .resolve_object(root.get("Count")?)
        .ok()?
        .as_integer()?;
    let kids = kids.as_array()?;
    if kids.len() != page_count
        || kids.iter().any(|kid| {
            document.resolve_object(kid).ok().and_then(|object| {
                object
                    .as_dict()?
                    .get("Type")?
                    .as_name()
                    .map(|name| name == "Page")
            }) != Some(true)
        })
    {
        return None;
    }
    flat_page_order(kids, count)
}

fn flat_page_order(kids: &[Object], count: i64) -> Option<Vec<usize>> {
    if usize::try_from(count).ok()? != kids.len() {
        return None;
    }
    let refs: Vec<_> = kids
        .iter()
        .map(Object::as_reference)
        .collect::<Option<_>>()?;
    let mut indices: Vec<_> = (0..refs.len()).collect();
    indices.sort_by_key(|&index| (refs[index].id, refs[index].r#gen));
    Some(indices)
}

fn validate_page_tree_root(document: &PdfDocument) -> Result<(), String> {
    let catalog = document.catalog().map_err(|error| error.to_string())?;
    let pages = catalog
        .as_dict()
        .and_then(|catalog| catalog.get("Pages"))
        .ok_or("PDF catalog has no page tree")?;
    let root = document
        .resolve_object(pages)
        .map_err(|error| error.to_string())?;
    let kids = root
        .as_dict()
        .and_then(|root| root.get("Kids"))
        .ok_or("PDF page tree root has no /Kids entry")?;
    let kids = document
        .resolve_object(kids)
        .map_err(|error| error.to_string())?;
    if kids.as_array().is_none() {
        return Err("PDF page tree root /Kids is not an array".into());
    }

    Ok(())
}

pub(super) fn extract_pdf_page(
    document: &PdfDocument,
    page_index: usize,
    budget: &mut ImageBudget,
) -> Result<(Vec<StyledLine>, Vec<PositionedImage>), String> {
    let mut lines = document.extract_text_lines(page_index).map_err(|error| {
        format!(
            "PDF text extraction failed on page {}: {error}",
            page_index + 1
        )
    })?;
    super::links::repair_page_text(document, page_index, &mut lines);
    let mut lines = text_lines_to_styled_lines(lines);
    if let Ok(paths) = document.extract_paths(page_index) {
        let rules = paths
            .iter()
            .filter(|path| is_orange_quote_rule(path))
            .map(|path| path.rendered_bbox())
            .collect::<Vec<_>>();
        mark_lines_with_quote_rules(&mut lines, &rules);
    }
    let mut images = extract_pdf_page_images(document, page_index, budget);
    if images.is_empty() {
        images = extract_vector_page_images(document, page_index, &lines, budget);
    }
    Ok((lines, images))
}

#[cfg(test)]
pub(super) fn finalize_pages(
    pages: Vec<Vec<StyledLine>>,
    page_count: usize,
) -> Result<ExtractedText, String> {
    let page_images = vec![Vec::new(); pages.len()];
    finalize_pages_with_images(pages, page_images, page_count)
}

pub(super) fn finalize_pages_with_images(
    mut pages: Vec<Vec<StyledLine>>,
    mut page_images: Vec<Vec<PositionedImage>>,
    page_count: usize,
) -> Result<ExtractedText, String> {
    page_images.resize_with(pages.len(), Vec::new);
    page_images.truncate(pages.len());
    remove_skladchik_ad_pages(&mut pages, &mut page_images);
    strip_trailing_sponsr_navigation(&mut pages, &mut page_images);
    page_images.truncate(pages.len());
    // Printed page numbering normally starts at 1 on the first content page, so
    // labels must be compared after leading advertisement pages are removed.
    strip_page_labels_by_content_position(&mut pages);
    if let Some(first_page) = pages.first_mut() {
        strip_sponsr_preamble(first_page);
        strip_crimsonanalytics_preamble(first_page);
    }
    strip_sponsr_branding(&mut pages);
    strip_images_above_first_content_line(&pages, &mut page_images);
    expand_quote_spans(&mut pages, &mut page_images);

    let first_page = pages
        .first()
        .map(|lines| {
            normalize_text(
                &lines
                    .iter()
                    .map(StyledLine::text)
                    .collect::<Vec<_>>()
                    .join("\n"),
            )
        })
        .unwrap_or_default();
    let page_text = pages_to_text(&pages);
    let full_text = normalize_text(&page_text);
    if !full_text.chars().any(char::is_alphanumeric) {
        return Err("PDF contains no usable native text".into());
    }
    let html = lines_and_images_to_html(&pages, &page_images);
    let markdown = html_to_markdown(&html);
    Ok(ExtractedText {
        full_text,
        html,
        markdown,
        first_page,
        page_count,
    })
}

pub(super) fn strip_images_above_first_content_line(
    pages: &[Vec<StyledLine>],
    page_images: &mut [Vec<PositionedImage>],
) {
    let (Some(first_page), Some(first_page_images)) = (pages.first(), page_images.first_mut())
    else {
        return;
    };
    let Some(first_content_y) = first_page
        .iter()
        .find(|line| !line.text().trim().is_empty())
        .map(|line| line.y)
    else {
        return;
    };
    first_page_images.retain(|image| image.y.is_none_or(|image_y| image_y <= first_content_y));
}

#[cfg(test)]
#[allow(unused_imports)]
mod tests {
    #[test]
    fn flat_page_order_sorts_refs_and_checks_shape() {
        use pdf_oxide::object::ObjectRef;

        let low = Object::Reference(ObjectRef { id: 2, r#gen: 0 });
        let high = Object::Reference(ObjectRef { id: 3, r#gen: 0 });
        assert_eq!(
            flat_page_order(&[low.clone(), high.clone()], 2),
            Some(vec![0, 1])
        );
        assert_eq!(flat_page_order(&[high.clone(), low], 2), Some(vec![1, 0]));
        assert_eq!(flat_page_order(std::slice::from_ref(&high), 2), None);
        assert_eq!(flat_page_order(&[Object::Array(vec![high])], 1), None);
    }

    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::images::*;
    use crate::pdf::layout::*;
    use crate::pdf::render::*;
    use crate::pdf::site::crimsonanalytics::*;
    use crate::pdf::site::newsdesk::*;
    use crate::pdf::site::skladchik::*;
    use crate::pdf::site::snmi::*;
    use crate::pdf::site::sponsr::*;
    use crate::pdf::site::*;
    use crate::pdf::test_support::*;
    use base64::Engine as _;
    use pdf_oxide::extractors::{ColorSpace, ImageData, PdfImage, PixelFormat};
    use pdf_oxide::geometry::Rect;
    use pdf_oxide::layout::{FontWeight, TextChar, TextLine, Word};
    use rand::{Rng, RngCore, SeedableRng, rngs::StdRng};
    use spellbook::Dictionary;

    #[test]
    fn pdf_entry_point_rejects_non_pdf_and_oversized_data_before_parsing() {
        assert!(matches!(
            extract_pdf(b"not a pdf", 1024),
            Err(error) if error == "source is not a PDF file"
        ));
        assert!(matches!(
            extract_pdf(b"%PDF-too-large", 4),
            Err(error) if error == "PDF exceeds configured size limit"
        ));
    }

    #[test]
    fn malformed_tounicode_cmap_does_not_panic() {
        let bytes = include_bytes!("../../fuzz/corpus/pdf_bytes/cmap-invalid-utf8.pdf");

        assert!(extract_pdf(bytes, 2 * 1024 * 1024).is_err());
    }

    #[test]
    fn malformed_pdf_with_utf8_object_header_does_not_panic() {
        let bytes = include_bytes!("../../fuzz/corpus/pdf_bytes/utf8_obj_boundary_crash");

        let _ = extract_pdf(bytes, 2 * 1024 * 1024);
    }

    #[test]
    fn pdf_opening_title_and_lead_stay_separate_blocks_without_bold_title() {
        let extracted = extract_pdf(
            &styled_pdf_page(&[
                ("Ancient tribes share green", 22.5, 760.0),
                ("technologies", 22.5, 733.0),
                ("Today nothing matters more than kindness.", 15.0, 697.0),
                ("First body paragraph wraps", 15.0, 620.0),
                ("across two lines.", 15.0, 600.5),
                ("Second body paragraph follows.", 15.0, 540.0),
            ]),
            1024 * 1024,
        )
        .unwrap();
        assert_eq!(
            extracted.html,
            "<h2>Ancient tribes share green technologies</h2>\n<p>Today nothing matters more than kindness.</p>\n<p>First body paragraph wraps across two lines.</p>\n<p>Second body paragraph follows.</p>"
        );
    }

    #[test]
    fn pdf_oxide_default_text_extraction_preserves_page_text_and_safe_html() {
        let extracted = extract_pdf(
            &simple_pdf_pages(&["First page text", "Second page text"]),
            1024 * 1024,
        )
        .unwrap();
        assert_eq!(extracted.page_count, 2);
        assert!(
            extracted.full_text.contains("First page text"),
            "{}",
            extracted.full_text
        );
        assert!(
            extracted.full_text.contains("Second page text"),
            "{}",
            extracted.full_text
        );
        assert!(
            extracted.full_text.find("First page text").unwrap()
                < extracted.full_text.find("Second page text").unwrap()
        );
        assert!(
            extracted.html.contains("First page text"),
            "{}",
            extracted.html
        );
        assert!(
            extracted.html.contains("Second page text"),
            "{}",
            extracted.html
        );
        assert!(!extracted.html.contains("<script"));
    }

    #[test]
    fn extraction_preserves_source_spelling_in_text_html_first_page_and_markdown() {
        let mut source = line("посвоему, мини-холлинг", 12.0);
        source.runs[0].bold = true;
        let extracted = finalize_pages(vec![vec![source]], 1).unwrap();
        let source_text = "посвоему, мини-холлинг";
        assert_eq!(extracted.full_text, source_text);
        assert_eq!(extracted.first_page, source_text);
        assert_eq!(
            extracted.html,
            format!("<p><strong>{source_text}</strong></p>")
        );
        assert_eq!(extracted.markdown, format!("**{source_text}**"));
    }

    #[test]
    fn pdf_without_an_extractable_text_layer_fails_without_ocr() {
        let error = extract_pdf(&simple_pdf_pages(&[""]), 1024 * 1024)
            .expect_err("an empty text layer must not publish an empty article");
        assert!(error.contains("no usable native text"), "{error}");
    }

    #[test]
    fn cache_fingerprint_contains_pdf_oxide_and_processing_revision() {
        let source = "source-md5";
        let processed = cache_fingerprint(source);
        assert_eq!(processed, format!("pdf-text-v59:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v57:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v56:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v53:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v49:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v47:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v46:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v45:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v44:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v42:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v41:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v40:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v39:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v38:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v35:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v31:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v29:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v28:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v27:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v26:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v25:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v24:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v23:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v22:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v20:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v19:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v18:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v17:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v16:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v15:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v14:pdf_oxide:{source}"));
        assert_ne!(processed, format!("pdf-text-v13:pdfium:{source}"));
        assert_ne!(processed, format!("pdf-text-v13:marker:{source}"));
        assert_ne!(processed, source);
        assert_eq!(cache_fingerprint(source), processed);
    }
}
