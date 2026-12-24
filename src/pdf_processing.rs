use base64::{Engine, engine::general_purpose::STANDARD};
use chrono::{NaiveDate, NaiveDateTime};
use image::{DynamicImage, GenericImageView, ImageEncoder, codecs::jpeg::JpegEncoder};
use pdf_oxide::PdfDocument;
use pdf_oxide::extractors::PdfImage;
use pdf_oxide::geometry::Rect;
use pdf_oxide::layout::TextLine;
use pdf_oxide::rendering::{ImageFormat, RenderOptions, render_page_region};
use spellbook::Dictionary;
use std::sync::OnceLock;

#[derive(Debug)]
pub struct ExtractedText {
    pub full_text: String,
    pub html: String,
    pub markdown: String,
    pub first_page: String,
    pub page_count: usize,
}

const EXTRACTION_PIPELINE_REVISION: u32 = 54;
const PROSE_ABBREVIATIONS: &[&str] = &["ув.", "т. д.", "т. п.", "т. е."];
const MAX_PDF_IMAGE_COUNT: usize = 100;
const MAX_PDF_IMAGE_DIMENSION: u32 = 20_000;
const MAX_PDF_IMAGE_PIXELS: u64 = 8_000_000;
const MAX_PDF_TOTAL_IMAGE_PIXELS: u64 = 32_000_000;
const MAX_PDF_INLINE_IMAGE_BYTES: usize = 8 * 1024 * 1024;
const TRAILING_DISCLAIMER_SEARCH_PAGES: usize = 3;
const LITERAL_MARKDOWN_DISCLAIMER: &str = "**это не инвестиционные рекомендации**";
const INVESTMENT_DISCLAIMER_END: &str =
    "данный документ не является личной инвестиционной рекомендацией";
static RUSSIAN_DICTIONARY: OnceLock<Option<Dictionary>> = OnceLock::new();

const RUSSIAN_AFFIXES: &str = include_str!("../data/russian-hunspell/ru_RU.aff");
const RUSSIAN_WORDS: &str = include_str!("../data/russian-hunspell/ru_RU.dic");

#[derive(Clone, Debug)]
struct StyledRun {
    text: String,
    bold: bool,
    italic: bool,
}

#[derive(Clone, Debug)]
struct StyledLine {
    runs: Vec<StyledRun>,
    size: f32,
    gap_before: f32,
    left: f32,
    y: f32,
    quote_member: bool,
}

#[derive(Clone, Debug)]
struct PositionedImage {
    y: Option<f32>,
    html: String,
    quote_member: bool,
}

impl StyledLine {
    fn text(&self) -> String {
        self.runs.iter().map(|run| run.text.as_str()).collect()
    }
}

fn is_orange_quote_rule(path: &pdf_oxide::elements::PathContent) -> bool {
    let bbox = path.rendered_bbox();
    let color = path.fill_color.or(path.stroke_color);
    bbox.width >= 1.0
        && bbox.width <= 5.0
        && bbox.height >= 12.0
        && bbox.height >= bbox.width * 3.0
        && color.is_some_and(|color| {
            color.r >= 0.9 && (0.45..=0.75).contains(&color.g) && (0.25..=0.65).contains(&color.b)
        })
}

fn mark_lines_with_quote_rules(lines: &mut [StyledLine], rules: &[Rect]) {
    for line in lines {
        let line_top = line.y + line.size;
        line.quote_member = rules.iter().any(|rule| {
            line.left >= rule.x + rule.width - 1.0
                && line.y <= rule.y + rule.height
                && line_top >= rule.y
        });
    }
}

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

    finalize_pages_with_images(pages, page_images, page_count)
}

#[derive(Default)]
struct ImageBudget {
    count: usize,
    pixels: u64,
    inline_bytes: usize,
}

fn extract_pdf_page(
    document: &PdfDocument,
    page_index: usize,
    budget: &mut ImageBudget,
) -> Result<(Vec<StyledLine>, Vec<PositionedImage>), String> {
    let lines = document.extract_text_lines(page_index).map_err(|error| {
        format!(
            "PDF text extraction failed on page {}: {error}",
            page_index + 1
        )
    })?;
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

fn image_within_budget(width: u32, height: u32, budget: &mut ImageBudget) -> bool {
    let pixels = u64::from(width).saturating_mul(u64::from(height));
    if width == 0
        || height == 0
        || width > MAX_PDF_IMAGE_DIMENSION
        || height > MAX_PDF_IMAGE_DIMENSION
        || pixels > MAX_PDF_IMAGE_PIXELS
        || budget.pixels.saturating_add(pixels) > MAX_PDF_TOTAL_IMAGE_PIXELS
    {
        return false;
    }
    budget.pixels = budget.pixels.saturating_add(pixels);
    true
}

fn inline_image_within_budget(html: &str, budget: &mut ImageBudget) -> bool {
    if budget.inline_bytes.saturating_add(html.len()) > MAX_PDF_INLINE_IMAGE_BYTES {
        return false;
    }
    budget.inline_bytes += html.len();
    true
}

fn extract_pdf_page_images(
    document: &PdfDocument,
    page_index: usize,
    budget: &mut ImageBudget,
) -> Vec<PositionedImage> {
    let mut positioned = Vec::new();
    let images = match document.extract_images(page_index) {
        Ok(images) => images,
        Err(error) => {
            tracing::warn!(page = page_index + 1, %error, "PDF page image extraction failed; continuing with text");
            return positioned;
        }
    };
    for (index, image) in images.into_iter().enumerate() {
        if budget.count >= MAX_PDF_IMAGE_COUNT {
            tracing::warn!(
                page = page_index + 1,
                "PDF image count limit reached; later images are omitted"
            );
            break;
        }
        budget.count += 1;
        if let Some(image) = process_pdf_page_image(image, page_index, index, budget) {
            positioned.push(image);
        }
    }
    positioned
}

fn process_pdf_page_image(
    image: PdfImage,
    page_index: usize,
    index: usize,
    budget: &mut ImageBudget,
) -> Option<PositionedImage> {
    if !check_image_dimensions(
        image.width(),
        image.height(),
        budget,
        page_index,
        index,
        "PDF image exceeds decoding limits; image omitted",
    ) {
        return None;
    }
    let (uri, width, height) = optimized_pdf_image(&image, page_index, index)?;
    positioned_inline_image(
        &uri,
        width,
        height,
        image.bbox().map(|bbox| bbox.y + bbox.height / 2.0),
        budget,
        page_index,
        index,
    )
}

fn optimized_pdf_image(
    image: &PdfImage,
    page_index: usize,
    index: usize,
) -> Option<(String, u32, u32)> {
    match optimize_pdf_image(image) {
        Ok(Some(image)) => Some(image),
        Ok(None) => {
            tracing::debug!(
                page = page_index + 1,
                image = index + 1,
                "Recognized Skladchik promotional image omitted"
            );
            None
        }
        Err(error) => {
            tracing::warn!(page = page_index + 1, image = index + 1, %error, "PDF image processing failed; image omitted");
            None
        }
    }
}

fn extract_vector_page_images(
    document: &PdfDocument,
    page_index: usize,
    lines: &[StyledLine],
    budget: &mut ImageBudget,
) -> Vec<PositionedImage> {
    let mut positioned = Vec::new();
    for (index, (bbox, image)) in extract_vector_figures(document, page_index, lines)
        .into_iter()
        .enumerate()
    {
        if budget.count >= MAX_PDF_IMAGE_COUNT {
            tracing::warn!(
                page = page_index + 1,
                "PDF image count limit reached; later images are omitted"
            );
            break;
        }
        budget.count += 1;
        if let Some(image) = process_vector_figure(image, bbox, page_index, index, budget) {
            positioned.push(image);
        }
    }
    positioned
}

fn process_vector_figure(
    image: DynamicImage,
    bbox: Rect,
    page_index: usize,
    index: usize,
    budget: &mut ImageBudget,
) -> Option<PositionedImage> {
    if !check_image_dimensions(
        image.width(),
        image.height(),
        budget,
        page_index,
        index,
        "Rendered PDF figure exceeds decoding limits; image omitted",
    ) {
        return None;
    }
    let (uri, width, height) = optimize_decoded_image(image).map_err(|error| {
        tracing::warn!(page = page_index + 1, image = index + 1, %error, "PDF vector figure rendering failed; figure omitted");
    }).ok()?;
    positioned_inline_image(
        &uri,
        width,
        height,
        Some(bbox.y + bbox.height / 2.0),
        budget,
        page_index,
        index,
    )
}

fn check_image_dimensions(
    width: u32,
    height: u32,
    budget: &mut ImageBudget,
    page: usize,
    index: usize,
    message: &str,
) -> bool {
    if image_within_budget(width, height, budget) {
        return true;
    }
    tracing::warn!(page = page + 1, image = index + 1, message);
    false
}

fn positioned_inline_image(
    uri: &str,
    width: u32,
    height: u32,
    y: Option<f32>,
    budget: &mut ImageBudget,
    page: usize,
    index: usize,
) -> Option<PositionedImage> {
    let html = inline_jpeg_image_html(uri, width, height)?;
    if !inline_image_within_budget(&html, budget) {
        tracing::warn!(
            page = page + 1,
            image = index + 1,
            inline_size = html.len(),
            "PDF inline image byte limit reached; image omitted"
        );
        return None;
    }
    Some(PositionedImage {
        y,
        html,
        quote_member: false,
    })
}

fn optimize_pdf_image(image: &PdfImage) -> Result<Option<(String, u32, u32)>, String> {
    let width = image.width();
    let height = image.height();
    let pixels = u64::from(width).saturating_mul(u64::from(height));
    if width == 0
        || height == 0
        || width > MAX_PDF_IMAGE_DIMENSION
        || height > MAX_PDF_IMAGE_DIMENSION
        || pixels > MAX_PDF_IMAGE_PIXELS
    {
        return Err("image dimensions exceed processing limits".into());
    }

    let decoded = image
        .to_dynamic_image()
        .map_err(|error| format!("image decoding failed: {error}"))?;
    if is_skladchik_banner(&decoded) {
        return Ok(None);
    }
    optimize_decoded_image(decoded).map(Some)
}

fn is_skladchik_banner(image: &DynamicImage) -> bool {
    let (width, height) = image.dimensions();
    if width < 400 || height < 30 || width < height.saturating_mul(8) {
        return false;
    }

    let pixels = image.to_rgb8();
    let mut orange_wordmark = 0usize;
    let mut mark_colors = [0usize; 7];
    let mark_width = (width / 6).max(1);
    for (x, _, pixel) in pixels.enumerate_pixels() {
        let [red, green, blue] = pixel.0;
        if red > 170 && (45..=175).contains(&green) && blue < 60 {
            orange_wordmark += 1;
        }
        if x < mark_width {
            let bucket = if red > 150 && green < 100 && blue < 100 {
                Some(0) // red
            } else if red > 170 && (80..=170).contains(&green) && blue < 70 {
                Some(1) // orange
            } else if red > 150 && green > 140 && blue < 90 {
                Some(2) // yellow
            } else if red < 100 && green > 120 && blue < 130 {
                Some(3) // green
            } else if red < 100 && green > 120 && blue > 120 {
                Some(4) // cyan
            } else if red < 100 && green < 130 && blue > 140 {
                Some(5) // blue
            } else if red > 120 && green < 100 && blue > 120 {
                Some(6) // purple
            } else {
                None
            };
            if let Some(bucket) = bucket {
                mark_colors[bucket] += 1;
            }
        }
    }

    let pixel_count = (width as usize).saturating_mul(height as usize).max(1);
    let mark_pixel_count = (mark_width as usize).saturating_mul(height as usize).max(1);
    let distinct_mark_colors = mark_colors
        .iter()
        .filter(|count| **count > mark_pixel_count / 100)
        .count();
    orange_wordmark * 100 / pixel_count > 20 && distinct_mark_colors >= 4
}

fn optimize_decoded_image(decoded: DynamicImage) -> Result<(String, u32, u32), String> {
    let width = decoded.width();
    let height = decoded.height();
    let rgba = decoded.to_rgba8();
    let mut rgb = image::RgbImage::new(width, height);
    for (x, y, pixel) in rgba.enumerate_pixels() {
        let alpha = u32::from(pixel[3]);
        let blend_white =
            |channel: u8| ((u32::from(channel) * alpha + 255 * (255 - alpha) + 127) / 255) as u8;
        rgb.put_pixel(
            x,
            y,
            image::Rgb([
                blend_white(pixel[0]),
                blend_white(pixel[1]),
                blend_white(pixel[2]),
            ]),
        );
    }

    let mut jpeg = Vec::new();
    JpegEncoder::new_with_quality(&mut jpeg, 95)
        .write_image(&rgb, width, height, image::ExtendedColorType::Rgb8)
        .map_err(|error| format!("JPEG intermediate encoding failed: {error}"))?;

    let mut parameters = caesium::parameters::CSParameters::new();
    parameters.jpeg.quality = 80;
    parameters.jpeg.preserve_icc = false;
    parameters.keep_metadata = false;
    parameters.keep_rotation = false;
    if width > 1200 {
        parameters.width = 1200;
    }
    let compressed = caesium::compress_in_memory(jpeg, &parameters)
        .map_err(|error| format!("libcaesium compression failed: {error}"))?;
    let output_width = width.min(1200);
    let output_height = if width > 1200 {
        ((u64::from(height) * 1200 + u64::from(width) / 2) / u64::from(width)) as u32
    } else {
        height
    };
    let data_uri = format!("data:image/jpeg;base64,{}", STANDARD.encode(compressed));
    Ok((data_uri, output_width, output_height))
}

fn extract_vector_figures(
    document: &PdfDocument,
    page_index: usize,
    lines: &[StyledLine],
) -> Vec<(Rect, DynamicImage)> {
    let Ok(media) = document.get_page_media_box(page_index) else {
        return Vec::new();
    };
    let page_width = media.2 - media.0;
    let Ok(paths) = document.extract_paths(page_index) else {
        return Vec::new();
    };
    let mut figures = Vec::new();
    for path in paths {
        let bbox = path.rendered_bbox();
        if bbox.width < page_width * 0.45
            || bbox.height < 80.0
            || bbox.width * bbox.height < 10_000.0
            || bbox.x < media.0
            || bbox.y < media.1
            || bbox.x + bbox.width > media.2
            || bbox.y + bbox.height > media.3
        {
            continue;
        }

        // A figure is a large vector path isolated between two text lines.
        // Page-wide frames and paths overlapping text are therefore excluded.
        let nearest_line_above = lines
            .iter()
            .map(|line| line.y)
            .filter(|line_y| *line_y >= bbox.y + bbox.height)
            .min_by(f32::total_cmp);
        let nearest_line_below = lines
            .iter()
            .map(|line| line.y)
            .filter(|line_y| *line_y <= bbox.y)
            .max_by(f32::total_cmp);
        if !nearest_line_above.is_some_and(|line_y| line_y - (bbox.y + bbox.height) >= 2.0)
            || !nearest_line_below.is_some_and(|line_y| bbox.y - line_y >= 2.0)
        {
            continue;
        }

        let padding = 2.0;
        let crop_x = (bbox.x - padding).max(media.0);
        let crop_y = (bbox.y - padding).max(media.1);
        let crop_right = (bbox.x + bbox.width + padding).min(media.2);
        let crop_top = (bbox.y + bbox.height + padding).min(media.3);
        let crop = (crop_x, crop_y, crop_right, crop_top);
        if let Some(image) = render_pdf_region(document, page_index, media, crop) {
            figures.push((bbox, image));
        }
    }
    figures
}

const VECTOR_RENDER_DPI: u32 = 150;
const VECTOR_RENDER_MAX_PIXELS: u64 = 4_000_000;

fn render_pdf_region(
    document: &PdfDocument,
    page_index: usize,
    media: (f32, f32, f32, f32),
    crop: (f32, f32, f32, f32),
) -> Option<DynamicImage> {
    if !render_budget_allows_page(media) {
        return None;
    }

    let region = crop_region_pt(media, crop)?;
    let mut options = RenderOptions::with_dpi(VECTOR_RENDER_DPI);
    options.format = ImageFormat::Png;
    options.max_output_pixels = VECTOR_RENDER_MAX_PIXELS;
    options.render_annotations = false;
    let Ok(rendered) = render_page_region(document, page_index, region, &options) else {
        tracing::debug!(page = page_index + 1, "PDF vector figure rendering failed");
        return None;
    };
    image::load_from_memory(&rendered.data).ok()
}

/// Keeps a full-page raster inside the image budget before the renderer allocates it.
fn render_budget_allows_page(media: (f32, f32, f32, f32)) -> bool {
    let scale = VECTOR_RENDER_DPI as f32 / 72.0;
    let width = (media.2 - media.0) * scale;
    let height = (media.3 - media.1) * scale;
    let pixels = width.ceil() * height.ceil();
    pixels.is_finite() && (0.0..=VECTOR_RENDER_MAX_PIXELS as f32).contains(&pixels)
}

/// Converts a `(left, bottom, right, top)` crop in PDF page points into the
/// `(x, y, width, height)` rect the renderer expects, relative to the media box.
fn crop_region_pt(
    media: (f32, f32, f32, f32),
    crop: (f32, f32, f32, f32),
) -> Option<(f32, f32, f32, f32)> {
    let width = crop.2 - crop.0;
    let height = crop.3 - crop.1;
    if !width.is_finite() || !height.is_finite() || width <= 0.0 || height <= 0.0 {
        return None;
    }
    Some((crop.0 - media.0, crop.1 - media.1, width, height))
}

fn inline_jpeg_image_html(data_uri: &str, width: u32, height: u32) -> Option<String> {
    let markup = format!(
        "<img src=\"{data_uri}\" alt=\"\" width=\"{width}\" height=\"{height}\" style=\"max-width:100%;height:auto\">"
    );
    is_safe_inline_jpeg_image_markup(&markup).then_some(markup)
}

fn is_safe_inline_jpeg_image_markup(markup: &str) -> bool {
    let Some(attributes) = markup.strip_prefix("<img src=\"data:image/jpeg;base64,") else {
        return false;
    };
    let Some((encoded, attributes)) = attributes.split_once("\" alt=\"\" width=\"") else {
        return false;
    };
    let Some((width, attributes)) = attributes.split_once("\" height=\"") else {
        return false;
    };
    let Some((height, attributes)) =
        attributes.split_once("\" style=\"max-width:100%;height:auto\">")
    else {
        return false;
    };
    if !attributes.is_empty() || encoded.is_empty() || encoded.len() % 4 != 0 {
        return false;
    }
    let mut padding = false;
    let mut padding_count = 0;
    for byte in encoded.bytes() {
        match byte {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'+' | b'/' if !padding => {}
            b'=' => {
                padding = true;
                padding_count += 1;
                if padding_count > 2 {
                    return false;
                }
            }
            _ => return false,
        }
    }
    let Ok(width) = width.parse::<u32>() else {
        return false;
    };
    let Ok(height) = height.parse::<u32>() else {
        return false;
    };
    width > 0 && width <= 1200 && height > 0 && height <= MAX_PDF_IMAGE_DIMENSION
}

fn text_lines_to_styled_lines(lines: Vec<TextLine>) -> Vec<StyledLine> {
    let mut styled = Vec::with_capacity(lines.len());
    let mut previous_top = None;
    let mut quote_stack = Vec::new();
    for line in lines {
        let mut runs = Vec::new();
        let mut previous_word: Option<(&str, f32)> = None;
        let mut previous_word_style = None;
        let mut previous_word_closed_quote = false;
        for word in &line.words {
            let text = word.text.trim();
            if text.is_empty() {
                continue;
            }
            if let Some((previous_text, previous_right)) = previous_word
                && (should_insert_word_space(
                    previous_text,
                    text,
                    word.bbox.x - previous_right,
                    word.avg_font_size,
                ) || (previous_word_closed_quote
                    && text.chars().next().is_some_and(char::is_alphanumeric)))
            {
                let (previous_bold, previous_italic) = previous_word_style.unwrap_or_default();
                runs.push(StyledRun {
                    text: " ".into(),
                    bold: previous_bold && word.is_bold,
                    italic: previous_italic && word.is_italic,
                });
            }
            runs.push(StyledRun {
                text: text.into(),
                bold: word.is_bold,
                italic: word.is_italic,
            });
            previous_word_closed_quote = update_quote_stack(text, &mut quote_stack);
            previous_word = Some((text, word.bbox.x + word.bbox.width));
            previous_word_style = Some((word.is_bold, word.is_italic));
        }
        if runs.is_empty() {
            continue;
        }
        let size = line
            .words
            .iter()
            .map(|word| word.avg_font_size)
            .fold(0.0_f32, f32::max)
            .max(1.0);
        let gap_before = previous_top
            .map(|top: f32| (top - line.bbox.y).max(0.0))
            .unwrap_or(0.0);
        previous_top = Some(line.bbox.y);
        styled.push(StyledLine {
            runs,
            size,
            gap_before,
            left: line.bbox.x,
            y: line.bbox.y,

            quote_member: false,
        });
    }
    styled
}

fn update_quote_stack(text: &str, quote_stack: &mut Vec<char>) -> bool {
    let mut closed_quote = false;
    for ch in text.chars() {
        if quote_stack.last() == Some(&ch) {
            quote_stack.pop();
            closed_quote = true;
        } else if let Some(close) = match ch {
            '„' => Some('“'),
            '«' => Some('»'),
            '“' => Some('”'),
            '‘' => Some('’'),
            _ => None,
        } {
            quote_stack.push(close);
        }
    }
    closed_quote
}

fn should_insert_word_space(previous: &str, next: &str, gap: f32, font_size: f32) -> bool {
    let Some(first_next) = next.chars().next() else {
        return false;
    };
    if matches!(
        first_next,
        ',' | '.' | ';' | ':' | '!' | '?' | '»' | '”' | '’' | ')' | ']' | '}'
    ) || previous.ends_with(['-', '‐', '‑'])
        || previous.ends_with(['«', '“', '‘', '(', '[', '{'])
        || matches!(first_next, '-' | '‐' | '‑')
    {
        return false;
    }

    // Opening parentheses begin parenthetical prose and are normally
    // separated from the preceding word even when PDF geometry is tight.
    if first_next == '(' {
        return true;
    }

    // Opening guillemets belong to the following quoted word, not the one
    // before them. Preserve the separating space even when PDF geometry is tight.
    if matches!(first_next, '«' | '„') {
        return true;
    }

    if crosses_latin_cyrillic_word_boundary(previous, next) {
        return true;
    }

    if crosses_letter_digit_boundary(previous, next) {
        return true;
    }

    gap > font_size.max(1.0) * 0.18
}

fn crosses_latin_cyrillic_word_boundary(previous: &str, next: &str) -> bool {
    let previous_char = previous
        .trim_end()
        .chars()
        .rev()
        .find(|ch| ch.is_alphanumeric());
    let next_char = next.chars().find(|ch| ch.is_alphanumeric());
    let (Some(previous_char), Some(next_char)) = (previous_char, next_char) else {
        return false;
    };

    (is_cyrillic(previous_char) && is_latin(next_char))
        || (is_latin(previous_char) && is_cyrillic(next_char))
}

fn crosses_letter_digit_boundary(previous: &str, next: &str) -> bool {
    let previous_char = previous
        .trim_end()
        .chars()
        .rev()
        .find(|ch| ch.is_alphanumeric());
    let next_char = next.chars().find(|ch| ch.is_alphanumeric());
    let (Some(previous_char), Some(next_char)) = (previous_char, next_char) else {
        return false;
    };

    (previous_char.is_alphabetic() && next_char.is_numeric())
        || (previous_char.is_numeric() && next_char.is_alphabetic())
}

fn is_latin(ch: char) -> bool {
    ch.is_ascii_alphabetic() || matches!(ch as u32, 0x00C0..=0x024F | 0x1E00..=0x1EFF)
}

fn is_cyrillic(ch: char) -> bool {
    matches!(ch as u32, 0x0400..=0x052F | 0x1C80..=0x1C8F | 0x2DE0..=0x2DFF | 0xA640..=0xA69F)
}

#[cfg(test)]
fn finalize_pages(pages: Vec<Vec<StyledLine>>, page_count: usize) -> Result<ExtractedText, String> {
    let page_images = vec![Vec::new(); pages.len()];
    finalize_pages_with_images(pages, page_images, page_count)
}

fn finalize_pages_with_images(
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

fn strip_images_above_first_content_line(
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

pub fn repair_sponsr_title_from_filename(filename: &str, extracted: &mut ExtractedText) {
    let Some(mut title) = sponsr_title_from_filename(filename) else {
        return;
    };
    let mut blocks = sponsr_body_blocks(&extracted.html, &title);
    let expanded_title_markup = blocks.first().and_then(|block| {
        let expanded_title = normalize_title_for_comparison(&strip_html_tags(block));
        is_expanded_article_title(&title, &expanded_title)
            .then(|| (expanded_title, strip_outer_article_block(block).to_owned()))
    });
    let heading = if let Some((expanded_title, title_markup)) = expanded_title_markup {
        title = expanded_title;
        blocks.remove(0);
        format!("<h2>{title_markup}</h2>")
    } else {
        format!("<h2><strong>{}</strong></h2>", escape_html(&title))
    };
    let html = render_sponsr_body(&heading, &blocks);
    extracted.html = html;
    extracted.markdown = html_to_markdown(&extracted.html);
    extracted.first_page = rebase_text_on_article_title(&extracted.first_page, &title, "\n");
    extracted.full_text = rebase_text_on_article_title(&extracted.full_text, &title, "\n\n");
}

fn sponsr_title_from_filename(filename: &str) -> Option<String> {
    let stem = filename
        .strip_suffix(".pdf")
        .or_else(|| filename.strip_suffix(".PDF"))?;
    let stem = stem
        .strip_suffix(" [skladchik.org]")
        .or_else(|| stem.strip_suffix(" [sklad"))
        .unwrap_or(stem);
    let title = stem
        .find('[')
        .map(|index| &stem[index..])
        .unwrap_or(stem)
        .replace("FAQ_", "FAQ:");
    let title = normalize_title_for_comparison(&title);
    title.starts_with('[').then_some(title)
}

fn sponsr_body_blocks<'a>(html: &'a str, title: &str) -> Vec<&'a str> {
    let mut blocks = html.lines().collect::<Vec<_>>();
    while blocks
        .first()
        .is_some_and(|block| is_sponsr_publication_metadata(block))
    {
        blocks.remove(0);
    }
    let recovered = blocks.first().is_some_and(|block| {
        let recovered = strip_html_tags(block);
        recovered.trim_start().starts_with("[Философское]")
            || normalize_title_for_comparison(&recovered) == normalize_title_for_comparison(title)
    });
    if recovered {
        blocks.remove(0);
    }
    while blocks
        .first()
        .is_some_and(|block| is_sponsr_publication_metadata(block))
    {
        blocks.remove(0);
    }
    blocks
}

fn render_sponsr_body(heading: &str, blocks: &[&str]) -> String {
    let mut html = heading.to_owned();
    let mut inside_quote = false;
    for block in blocks {
        html.push('\n');
        inside_quote |= block.contains("<blockquote>");
        let text = strip_html_tags(block);
        let rendered = if inside_quote {
            block
                .replace("<h1>", "<p>")
                .replace("</h1>", "</p>")
                .replace("<h2>", "<p>")
                .replace("</h2>", "</p>")
                .replace("<h3>", "<p>")
                .replace("</h3>", "</p>")
        } else if is_bold_sponsr_section(block, &text) {
            (*block).to_owned()
        } else {
            sponsr_heading_as_paragraph(block).unwrap_or_else(|| (*block).to_owned())
        };
        html.push_str(&rendered);
        if rendered.contains("</blockquote>") {
            inside_quote = false;
        }
    }
    html
}

fn is_bold_sponsr_section(block: &str, text: &str) -> bool {
    (block.starts_with("<h2>") || block.starts_with("<h3>"))
        && block.contains("<strong>")
        && text.trim() != "это не инвестиционные рекомендации"
        && text.chars().count() <= 100
}

fn sponsr_heading_as_paragraph(block: &str) -> Option<String> {
    ["h1", "h2", "h3"].iter().find_map(|tag| {
        block
            .strip_prefix(&format!("<{tag}>"))
            .and_then(|rest| rest.strip_suffix(&format!("</{tag}>")))
            .map(|body| format!("<p>{body}</p>"))
    })
}

pub fn remove_snmi_publication_timestamp(filename: &str, extracted: &mut ExtractedText) {
    if !is_snmi_filename(filename) {
        return;
    }

    extracted.full_text = remove_leading_timestamp(&extracted.full_text);
    extracted.first_page = remove_leading_timestamp(&extracted.first_page);

    let mut lines = extracted.html.lines().collect::<Vec<_>>();
    let first_text_line = lines
        .iter()
        .position(|line| !strip_html_tags(line).trim().is_empty());
    if let Some(index) = first_text_line {
        let is_timestamp = is_publication_timestamp(strip_html_tags(lines[index]).trim());
        if is_timestamp {
            lines.remove(index);
            extracted.html = lines.join("\n").trim_start().to_owned();
        }
    }
    extracted.markdown = remove_leading_timestamp(&html_to_markdown(&extracted.html));
}

fn is_snmi_filename(filename: &str) -> bool {
    let basename = filename.rsplit(['/', '\\']).next().unwrap_or(filename);
    let Some(date) = basename.strip_suffix(" [skladchik.org].pdf") else {
        return false;
    };
    date.len() == 10 && NaiveDate::parse_from_str(date, "%Y-%m-%d").is_ok()
}

fn remove_leading_timestamp(text: &str) -> String {
    let trimmed = text.trim_start();
    let Some(timestamp) = trimmed.get(..16) else {
        return text.to_owned();
    };
    if !is_publication_timestamp(timestamp) {
        return text.to_owned();
    }

    let remainder = &trimmed[16..];
    if remainder
        .chars()
        .next()
        .is_some_and(|character| !character.is_whitespace())
    {
        return text.to_owned();
    }

    remainder.trim_start().to_owned()
}

fn is_publication_timestamp(text: &str) -> bool {
    text.len() == 16
        && text.is_ascii()
        && NaiveDateTime::parse_from_str(text, "%d.%m.%Y %H:%M").is_ok()
}

pub fn filename_display_title(filename: &str) -> String {
    let basename = filename.rsplit(['/', '\\']).next().unwrap_or(filename);
    let stem = basename
        .strip_suffix(".pdf")
        .or_else(|| basename.strip_suffix(".PDF"))
        .unwrap_or(basename);
    stem.strip_suffix(" [skladchik.org]")
        .unwrap_or(stem)
        .to_owned()
}

fn is_sponsr_publication_metadata(block: &str) -> bool {
    let text = strip_html_tags(block).to_lowercase().replace('ё', "е");
    text == "sponsr"
        || text.contains("crimsonalter")
        || has_publication_timestamp(&text)
        || has_publication_date(&text)
        || is_reading_duration(&text)
        || has_publication_date_and_duration(&text)
}

fn is_expanded_article_title(preview_title: &str, candidate: &str) -> bool {
    let Some(suffix) = candidate.strip_prefix(preview_title) else {
        return false;
    };
    suffix.chars().next().is_some_and(|ch| {
        ch.is_whitespace()
            || matches!(
                ch,
                ':' | ',' | ';' | '.' | '!' | '?' | '—' | '–' | '-' | '«' | '('
            )
    })
}

fn strip_outer_article_block(block: &str) -> &str {
    ["p", "h1", "h2", "h3", "h4", "h5", "h6"]
        .iter()
        .find_map(|tag| {
            block
                .strip_prefix(&format!("<{tag}>"))
                .and_then(|content| content.strip_suffix(&format!("</{tag}>")))
        })
        .unwrap_or(block)
}

fn rebase_text_on_article_title(text: &str, title: &str, separator: &str) -> String {
    let remaining = if let Some(position) = text.find(title) {
        text[position + title.len()..].to_owned()
    } else {
        remove_publication_timestamp(text)
    };
    let remaining = remove_leading_sponsr_metadata_from_text(&remaining);
    if remaining.is_empty() {
        title.to_owned()
    } else {
        format!("{title}{separator}{remaining}")
    }
}

fn remove_leading_sponsr_metadata_from_text(text: &str) -> String {
    let mut remaining = text.trim_start().to_owned();
    loop {
        if remaining.is_empty() {
            return String::new();
        }
        if let Some(line_end) = remaining.find('\n') {
            let first_line = remaining[..line_end].trim();
            if first_line.is_empty() || is_sponsr_publication_metadata(first_line) {
                remaining = remaining[line_end + 1..].trim_start().to_owned();
                continue;
            }
            return remaining;
        }

        if let Some(cleaned) = remove_combined_date_duration_prefix(&remaining) {
            remaining = cleaned.trim_start().to_owned();
            continue;
        }
        if is_sponsr_publication_metadata(&remaining) {
            return String::new();
        }
        return remaining;
    }
}

fn has_publication_date(text: &str) -> bool {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    parts.len() == 3
        && parts[0]
            .trim_matches(|ch: char| !ch.is_ascii_digit())
            .parse::<u8>()
            .is_ok_and(|day| (1..=31).contains(&day))
        && is_russian_month(parts[1].trim_matches(|ch: char| !ch.is_alphabetic()))
        && parts[2].len() == 4
        && parts[2].chars().all(|ch| ch.is_ascii_digit())
}

fn is_russian_month(month: &str) -> bool {
    [
        "янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек",
    ]
    .iter()
    .any(|prefix| month.starts_with(prefix))
}

fn is_reading_duration(text: &str) -> bool {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    parts.len() == 2
        && parts[0].parse::<u32>().is_ok()
        && matches!(
            parts[1].trim_matches(|ch: char| !ch.is_alphabetic()),
            "минута" | "минуты" | "минут" | "минуту" | "час" | "часа" | "часов"
        )
}

fn has_publication_date_and_duration(text: &str) -> bool {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    parts.len() == 5
        && has_publication_date(&parts[..3].join(" "))
        && is_reading_duration(&parts[3..].join(" "))
}

fn remove_combined_date_duration_prefix(text: &str) -> Option<String> {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    if parts.len() < 5
        || !has_publication_date(&parts[..3].join(" "))
        || !is_reading_duration(&parts[3..5].join(" "))
    {
        return None;
    }
    let last_metadata_word = parts[4];
    let metadata_end = text.find(last_metadata_word)? + last_metadata_word.len();
    Some(text[metadata_end..].to_owned())
}

pub(crate) fn normalize_article_heading_html(html: &str, filename: &str) -> String {
    let first_heading = (1..=6)
        .filter_map(|level| {
            let opening = format!("<h{level}>");
            let closing = format!("</h{level}>");
            let start = html.find(&opening)?;
            let content_start = start + opening.len();
            let end = content_start + html[content_start..].find(&closing)? + closing.len();
            Some((start, content_start, end, level))
        })
        .min_by_key(|(start, _, _, _)| *start);
    let first_title = first_heading.filter(|(_, _, _, level)| *level <= 2);
    let (title, body, title_level) = if let Some((start, content_start, end, level)) = first_title {
        (
            format!(
                "<h2>{}</h2>",
                &html[content_start..end - format!("</h{level}>").len()]
            ),
            format!("{}{}", &html[..start], &html[end..]),
            level,
        )
    } else if is_snmi_filename(filename) {
        // The filename date remains the RSS item title, but it is metadata,
        // not an article heading when extraction did not find a title.
        if let Some((start, content_start, end, 3)) = first_heading {
            // Removing the leading timestamp heading can leave the article's
            // extracted title at h3. Promote it so published documents still
            // begin with their article title at the top heading level.
            (
                format!("<h2>{}</h2>", &html[content_start..end - "</h3>".len()]),
                format!("{}{}", &html[..start], &html[end..]),
                3,
            )
        } else {
            (String::new(), html.to_owned(), 2)
        }
    } else {
        let title = filename_display_title(filename);
        let title = if title.is_empty() {
            "Document"
        } else {
            title.as_str()
        };
        (
            format!("<h2>{}</h2>", escape_html(title)),
            html.to_owned(),
            1,
        )
    };

    let body = normalize_secondary_heading_levels(body.trim_matches('\n'), 2i8 - title_level as i8);
    let body = if is_snmi_filename(filename) {
        promote_standalone_bold_section_paragraphs(&body)
    } else {
        body
    };
    if title.is_empty() {
        body
    } else if body.is_empty() {
        title
    } else {
        format!("{title}\n{body}")
    }
}

fn promote_standalone_bold_section_paragraphs(html: &str) -> String {
    html.lines()
        .map(|line| {
            let trimmed = line.trim();
            let (open, close, bold_open, bold_close) =
                if trimmed.starts_with("<p><b>") && trimmed.ends_with("</b></p>") {
                    ("<p><b>", "</b></p>", "<b>", "</b>")
                } else if trimmed.starts_with("<p><strong>") && trimmed.ends_with("</strong></p>") {
                    ("<p><strong>", "</strong></p>", "<strong>", "</strong>")
                } else {
                    return line.to_owned();
                };
            let content = &trimmed[open.len()..trimmed.len() - close.len()];
            let stripped_text = strip_html_tags(content);
            let text = stripped_text.trim();
            let is_section_label = text.chars().count() <= 100
                && !text.chars().last().is_some_and(|ch| ".!?;:".contains(ch));
            if is_section_label {
                format!("<h3>{bold_open}{content}{bold_close}</h3>")
            } else {
                line.to_owned()
            }
        })
        .collect::<Vec<_>>()
        .join("\n")
}

fn normalize_secondary_heading_levels(html: &str, level_offset: i8) -> String {
    let mut output = String::with_capacity(html.len());
    let mut cursor = 0;
    let mut previous_level = 2u8;
    let mut open_level = None::<u8>;

    while let Some((start, end, source_level, closing)) = next_heading_tag(html, cursor) {
        output.push_str(&html[cursor..start]);
        let replacement = if closing {
            open_level.take().unwrap_or(source_level)
        } else {
            let desired_level = (source_level as i8 + level_offset).clamp(3, 6) as u8;
            let normalized_level = desired_level.min(previous_level.saturating_add(1)).max(3);
            previous_level = normalized_level;
            open_level = Some(normalized_level);
            normalized_level
        };
        if replacement <= 3 {
            if closing {
                output.push_str(&format!("</h{replacement}>"));
            } else {
                output.push_str(&format!("<h{replacement}>"));
            }
        } else if closing {
            output.push_str("</b></p>");
        } else {
            output.push_str("<p><b>");
        }
        cursor = end;
    }

    output.push_str(&html[cursor..]);
    output
}

fn next_heading_tag(html: &str, cursor: usize) -> Option<(usize, usize, u8, bool)> {
    (1..=6)
        .flat_map(|level| {
            [
                (format!("<h{level}>"), level, false),
                (format!("</h{level}>"), level, true),
            ]
        })
        .filter_map(|(tag, level, closing)| {
            html[cursor..].find(&tag).map(|relative| {
                (
                    cursor + relative,
                    cursor + relative + tag.len(),
                    level,
                    closing,
                )
            })
        })
        .min_by_key(|(start, _, _, _)| *start)
}

pub(crate) fn html_to_markdown(html: &str) -> String {
    let mut blocks = Vec::new();
    let mut quote_blocks = Vec::new();
    let mut in_quote = false;

    for raw_line in html.lines() {
        let mut line = raw_line.trim();
        if let Some(inner) = line.strip_prefix("<blockquote>") {
            in_quote = true;
            line = inner;
        }
        let closes_quote = in_quote && line.ends_with("</blockquote>");
        if closes_quote {
            line = line.strip_suffix("</blockquote>").unwrap_or(line);
        }
        let rendered = html_block_to_markdown(line);
        if !rendered.is_empty() {
            if in_quote {
                quote_blocks.push(rendered);
            } else {
                blocks.push(rendered);
            }
        }
        if closes_quote {
            if !quote_blocks.is_empty() {
                blocks.push(format!("> {}", quote_blocks.join("\n>\n> ")));
                quote_blocks.clear();
            }
            in_quote = false;
        }
    }

    if !quote_blocks.is_empty() {
        blocks.push(format!("> {}", quote_blocks.join("\n>\n> ")));
    }
    blocks.join("\n\n")
}

fn html_block_to_markdown(block: &str) -> String {
    for (tag, prefix) in [("h1", "## "), ("h2", "## "), ("h3", "### "), ("p", "")] {
        let open = format!("<{tag}>");
        let close = format!("</{tag}>");
        if let Some(content) = block
            .strip_prefix(&open)
            .and_then(|content| content.strip_suffix(&close))
        {
            return format!("{prefix}{}", html_inline_to_markdown(content));
        }
    }
    html_inline_to_markdown(block)
}

fn html_inline_to_markdown(input: &str) -> String {
    let mut output = String::new();
    let mut cursor = 0;
    while cursor < input.len() {
        let remaining = &input[cursor..];
        if remaining.starts_with("<img ")
            && let Some(tag_end) = remaining.find('>')
        {
            let tag_end = tag_end + 1;
            let tag = &remaining[..tag_end];
            if is_safe_inline_jpeg_image_markup(tag) {
                output.push_str(tag);
                cursor += tag_end;
                continue;
            }
        }
        let (token, replacement, is_formatting) = if remaining.starts_with("<strong>") {
            ("<strong>", Some("**"), true)
        } else if remaining.starts_with("</strong>") {
            ("</strong>", Some("**"), true)
        } else if remaining.starts_with("<b>") {
            ("<b>", Some("**"), true)
        } else if remaining.starts_with("</b>") {
            ("</b>", Some("**"), true)
        } else if remaining.starts_with("<em>") {
            ("<em>", Some("_"), true)
        } else if remaining.starts_with("</em>") {
            ("</em>", Some("_"), true)
        } else if remaining.starts_with("&amp;") {
            ("&amp;", Some("&"), false)
        } else if remaining.starts_with("&lt;") {
            ("&lt;", Some("<"), false)
        } else if remaining.starts_with("&gt;") {
            ("&gt;", Some(">"), false)
        } else {
            let Some(ch) = remaining.chars().next() else {
                break;
            };
            push_markdown_text(&mut output, ch);
            cursor += ch.len_utf8();
            continue;
        };
        if let Some(replacement) = replacement {
            if is_formatting {
                output.push_str(replacement);
            } else {
                for ch in replacement.chars() {
                    push_markdown_text(&mut output, ch);
                }
            }
        }
        cursor += token.len();
    }
    output
}

fn push_markdown_text(output: &mut String, ch: char) {
    if matches!(ch, '\\' | '*' | '_' | '`' | '[' | ']' | '<' | '>' | '|') {
        output.push('\\');
    }
    output.push(ch);
}

fn strip_html_tags(text: &str) -> String {
    let mut inside_tag = false;
    text.chars()
        .filter(|ch| match *ch {
            '<' => {
                inside_tag = true;
                false
            }
            '>' => {
                inside_tag = false;
                false
            }
            _ if inside_tag => false,
            _ => true,
        })
        .collect::<String>()
        .trim()
        .to_owned()
}

fn normalize_title_for_comparison(text: &str) -> String {
    text.split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .replace("и\u{0306}", "й")
        .replace("И\u{0306}", "Й")
}

fn has_publication_timestamp(text: &str) -> bool {
    let lower = text.to_lowercase();
    let has_month = [
        "янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек",
    ]
    .iter()
    .any(|month| lower.contains(month));
    has_month && text.split_whitespace().any(|part| {
        let mut split = part.split(':');
        matches!((split.next(), split.next()), (Some(hour), Some(minute))
            if (1..=2).contains(&hour.len()) && minute.len() == 2 && hour.chars().all(|ch| ch.is_ascii_digit()) && minute.chars().all(|ch| ch.is_ascii_digit()))
    })
}

fn remove_publication_timestamp(text: &str) -> String {
    let Some(line_end) = text.find('\n') else {
        let end = ["минута", "минут", "час", "часа", "часов"]
            .iter()
            .filter_map(|unit| text.find(unit).map(|index| index + unit.len()))
            .max();
        return end.map_or_else(
            || text.to_owned(),
            |end| {
                text[end..]
                    .trim_start_matches(|ch: char| ch.is_whitespace() || ch == '�')
                    .to_owned()
            },
        );
    };
    let first_line = &text[..line_end];
    let rest = &text[line_end + 1..];
    if has_publication_timestamp(first_line) {
        return rest.trim_start().to_owned();
    }
    text.to_owned()
}

fn push_styled_char(runs: &mut Vec<StyledRun>, ch: char, bold: bool, italic: bool) {
    if let Some(run) = runs
        .last_mut()
        .filter(|run| run.bold == bold && run.italic == italic)
    {
        run.text.push(ch);
    } else {
        runs.push(StyledRun {
            text: ch.to_string(),
            bold,
            italic,
        });
    }
}

fn strip_page_label_lines(lines: &mut Vec<StyledLine>, page_number: usize) {
    let expected = page_number.to_string();
    lines.retain(|line| line.text().trim() != expected);
}

fn strip_page_labels_by_content_position(pages: &mut [Vec<StyledLine>]) {
    for (page_index, lines) in pages.iter_mut().enumerate() {
        strip_page_label_lines(lines, page_index + 1);
    }
}

fn is_skladchik_promotion(text: &str) -> bool {
    let normalized = normalized_promotion_text(text);
    normalized.contains("skladchik org")
        && normalized.contains("ты еще не в клубе")
        && normalized.contains("что такое клуб складчик")
}

fn is_skladchik_purchase_promotion(text: &str) -> bool {
    let normalized = normalized_promotion_text(text);
    normalized.starts_with("куплено на") && normalized.contains("skladchik org")
}

fn normalized_promotion_text(text: &str) -> String {
    text.to_lowercase()
        .replace('ё', "е")
        .chars()
        .map(|ch| if ch.is_alphanumeric() { ch } else { ' ' })
        .collect::<String>()
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
}

fn is_skladchik_boundary_ad(lines: &[StyledLine]) -> bool {
    let text = lines
        .iter()
        .map(StyledLine::text)
        .collect::<Vec<_>>()
        .join("\n");
    is_skladchik_promotion(&text) || is_skladchik_purchase_promotion(&text)
}

fn remove_skladchik_ad_pages(
    pages: &mut Vec<Vec<StyledLine>>,
    page_images: &mut Vec<Vec<PositionedImage>>,
) {
    let mut page_index = 0;
    while page_index < pages.len() {
        if is_skladchik_boundary_ad(&pages[page_index]) {
            pages.remove(page_index);
            page_images.remove(page_index);
        } else {
            page_index += 1;
        }
    }
}

fn strip_trailing_sponsr_navigation(
    pages: &mut Vec<Vec<StyledLine>>,
    page_images: &mut Vec<Vec<PositionedImage>>,
) {
    let trailing_start = pages.len().saturating_sub(TRAILING_DISCLAIMER_SEARCH_PAGES);
    let newsdesk_marker = normalized_promotion_text("Пропуск на новостной деск");
    let mut newsdesk_navigation = None;
    for (page_index, page) in pages.iter().enumerate().skip(trailing_start) {
        for (line_index, line) in page.iter().enumerate() {
            if normalized_promotion_text(&line.text()) == newsdesk_marker {
                newsdesk_navigation = Some((page_index, line_index));
            }
        }
    }
    if let Some((page_index, line_index)) = newsdesk_navigation {
        let mut teaser_count = 0;
        let mut has_newsdesk_date = false;
        let article_body_size = body_text_size(&pages[..page_index]);
        let mut only_navigation_content = true;
        for (candidate_page, page) in pages.iter().enumerate().skip(page_index) {
            let start = if candidate_page == page_index {
                line_index + 1
            } else {
                0
            };
            for line in page.iter().skip(start) {
                let text = line.text();
                if !text.trim().is_empty() {
                    if text.trim_start().starts_with('[') {
                        teaser_count += text.matches('[').count();
                    }
                    has_newsdesk_date |= is_newsdesk_publication_date(&text);
                    only_navigation_content &= is_newsdesk_endmatter_line(line, article_body_size)
                        || (teaser_count >= 2
                            && is_wrapped_newsdesk_teaser_line(line, article_body_size));
                }
            }
        }
        if only_navigation_content && teaser_count >= 2 && has_newsdesk_date {
            let marker_y = pages[page_index][line_index].y;
            pages[page_index].truncate(line_index);
            pages.truncate(page_index + 1);
            page_images[page_index]
                .retain(|image| image.y.is_some_and(|image_y| image_y >= marker_y));
            page_images.truncate(page_index + 1);
            return;
        }
    }

    let mut tokens = Vec::new();
    for (page_index, page) in pages.iter().enumerate().skip(trailing_start) {
        for (line_index, line) in page.iter().enumerate() {
            for token in normalized_promotion_text(&line.text()).split_whitespace() {
                tokens.push((token.to_owned(), page_index, line_index));
            }
        }
    }

    let marker_tokens = INVESTMENT_DISCLAIMER_END
        .split_whitespace()
        .collect::<Vec<_>>();
    let marker_start = tokens.windows(marker_tokens.len()).rposition(|window| {
        window
            .iter()
            .map(|(token, _, _)| token.as_str())
            .eq(marker_tokens.iter().copied())
    });
    let Some(marker_start) = marker_start else {
        return;
    };
    let (_, page_index, line_index) = tokens[marker_start + marker_tokens.len() - 1];
    pages[page_index].truncate(line_index + 1);
    pages.truncate(page_index + 1);
    page_images.truncate(page_index + 1);
}

fn is_newsdesk_endmatter_line(line: &StyledLine, article_body_size: f32) -> bool {
    let text = line.text();
    let trimmed = text.trim();
    let normalized = normalized_promotion_text(trimmed);
    trimmed.starts_with('[')
        || is_newsdesk_publication_date(trimmed)
        || normalized.starts_with("куплено на")
        || normalized.starts_with("этот контент куплен на")
        || normalized.contains("skladchik org")
        || normalized.contains("все самые свежие курсы")
        || line.size >= article_body_size * 1.08
}

fn is_wrapped_newsdesk_teaser_line(line: &StyledLine, article_body_size: f32) -> bool {
    if line.size < article_body_size * 0.9 || line.size >= article_body_size * 1.08 {
        return false;
    }
    let text = line.text();
    let trimmed = text.trim();
    if trimmed.is_empty() || trimmed.starts_with('[') || is_newsdesk_publication_date(trimmed) {
        return false;
    }

    let without_closing_punctuation = trimmed.trim_end_matches(['»', '”', '"', '\'', ')', ']']);
    !without_closing_punctuation
        .chars()
        .last()
        .is_some_and(|character| matches!(character, '.' | '!' | '?' | '…'))
}

fn is_newsdesk_publication_date(text: &str) -> bool {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    parts.windows(3).any(|date| {
        let day = date[0]
            .trim_matches(|ch: char| !ch.is_ascii_digit())
            .parse::<u8>();
        day.is_ok_and(|day| (1..=31).contains(&day))
            && is_russian_month(date[1].trim_matches(|ch: char| !ch.is_alphabetic()))
            && (date[2].contains(':')
                || date[2]
                    .trim_matches(|ch: char| !ch.is_ascii_digit())
                    .parse::<u16>()
                    .is_ok_and(|year| (1900..=2100).contains(&year)))
    })
}

#[cfg(test)]
fn is_xml_10_char(ch: char) -> bool {
    matches!(ch, '\u{9}' | '\u{a}' | '\u{d}')
        || ('\u{20}'..='\u{d7ff}').contains(&ch)
        || ('\u{e000}'..='\u{fffd}').contains(&ch)
        || ('\u{10000}'..='\u{10ffff}').contains(&ch)
}

pub fn normalize_text(input: &str) -> String {
    let clean = input
        .replace(['\0', '\u{fffd}'], "")
        .replace("\r\n", "\n")
        .replace('\r', "\n");
    let mut paragraphs = Vec::new();
    let mut current = Vec::new();
    for line in clean.lines() {
        let line = line.split_whitespace().collect::<Vec<_>>().join(" ");
        if line.is_empty() {
            if !current.is_empty() {
                paragraphs.push(current.join(" "));
                current.clear();
            }
        } else {
            current.push(line);
        }
    }
    if !current.is_empty() {
        paragraphs.push(current.join(" "));
    }
    paragraphs.join("\n\n")
}

#[cfg(test)]
pub fn text_to_safe_html(text: &str) -> String {
    text.split("\n\n")
        .map(str::trim)
        .filter(|paragraph| !paragraph.is_empty())
        .map(|paragraph| format!("<p>{}</p>", escape_html(paragraph)))
        .collect::<Vec<_>>()
        .join("\n")
}

fn escape_html(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
}

fn styled_runs_html(runs: &[StyledRun]) -> String {
    let mut coalesced = Vec::new();
    let mut index = 0;
    while index < runs.len() {
        let run = &runs[index];
        if run.text.chars().all(char::is_whitespace)
            && !coalesced.is_empty()
            && index + 1 < runs.len()
            && coalesced.last().is_some_and(|last: &StyledRun| {
                last.bold == runs[index + 1].bold && last.italic == runs[index + 1].italic
            })
        {
            if let Some(previous) = coalesced.last_mut() {
                previous.text.push_str(&run.text);
                previous.text.push_str(&runs[index + 1].text);
                index += 2;
            } else {
                append_runs(&mut coalesced, std::slice::from_ref(run));
                index += 1;
            }
            continue;
        }
        append_runs(&mut coalesced, std::slice::from_ref(run));
        index += 1;
    }

    let mut html = String::new();
    let mut open_tags: Vec<&str> = Vec::new();
    for run in &coalesced {
        // Keep italic as the outer element so bold phrases inside an italic
        // passage do not split the passage into repeated <em> elements.
        let mut tags = Vec::new();
        if run.italic {
            tags.push("em");
        }
        if run.bold {
            tags.push("strong");
        }

        let shared = open_tags
            .iter()
            .zip(&tags)
            .take_while(|(open, wanted)| open == wanted)
            .count();
        for tag in open_tags[shared..].iter().rev() {
            html.push_str(&format!("</{tag}>"));
        }
        for tag in &tags[shared..] {
            html.push_str(&format!("<{tag}>"));
        }
        open_tags = tags;
        html.push_str(&escape_html(&run.text));
    }
    for tag in open_tags.iter().rev() {
        html.push_str(&format!("</{tag}>"));
    }
    html
}

fn append_runs(target: &mut Vec<StyledRun>, runs: &[StyledRun]) {
    for run in runs {
        if let Some(last) = target
            .last_mut()
            .filter(|last| last.bold == run.bold && last.italic == run.italic)
        {
            last.text.push_str(&run.text);
        } else {
            target.push(run.clone());
        }
    }
}

fn first_content_style(line: &StyledLine) -> Option<(bool, bool)> {
    line.runs
        .iter()
        .find(|run| !run.text.trim().is_empty())
        .map(|run| (run.bold, run.italic))
}

fn last_content_style(line: &StyledLine) -> Option<(bool, bool)> {
    line.runs
        .iter()
        .rev()
        .find(|run| !run.text.trim().is_empty())
        .map(|run| (run.bold, run.italic))
}

fn push_line_separator(target: &mut Vec<StyledRun>, next_runs: &[StyledRun]) {
    let Some(previous) = target.last() else {
        return;
    };
    let next = next_runs.first();
    let previous_has_space = previous
        .text
        .chars()
        .last()
        .is_some_and(char::is_whitespace);
    let previous_bold = previous.bold;
    let previous_italic = previous.italic;
    let next_has_space = next
        .and_then(|run| run.text.chars().next())
        .is_some_and(char::is_whitespace);
    let next_bold = next.is_some_and(|run| run.bold);
    let next_italic = next.is_some_and(|run| run.italic);
    let previous_text = target
        .iter()
        .map(|run| run.text.as_str())
        .collect::<String>();
    let next_text = next_runs
        .iter()
        .map(|run| run.text.as_str())
        .collect::<String>();
    if hyphenated_line_continuation(&previous_text, &next_text) {
        if discretionary_line_hyphen(&previous_text, &next_text) {
            remove_line_ending_hyphen_from_runs(target);
        }
        return;
    }
    if previous_has_space || next_has_space {
        return;
    }
    let bold = previous_bold && next_bold;
    let italic = previous_italic && next_italic;
    push_styled_char(target, ' ', bold, italic);
}

fn remove_line_ending_hyphen_from_runs(runs: &mut Vec<StyledRun>) {
    if let Some(last) = runs.last_mut() {
        let content_end = last.text.trim_end().len();
        last.text.truncate(content_end);
        if last
            .text
            .chars()
            .next_back()
            .is_some_and(|ch| matches!(ch, '-' | '‐' | '‑'))
        {
            last.text.pop();
        }
    }
    while runs.last().is_some_and(|run| run.text.is_empty()) {
        runs.pop();
    }
}

fn remove_line_ending_hyphen(text: &mut String) {
    let content_end = text.trim_end().len();
    text.truncate(content_end);
    if text
        .chars()
        .next_back()
        .is_some_and(|ch| matches!(ch, '-' | '‐' | '‑'))
    {
        text.pop();
    }
}

fn hyphenated_line_continuation(previous: &str, next: &str) -> bool {
    let previous = previous.trim_end();
    let next = next.trim_start();
    let ends_with_hyphen = previous
        .chars()
        .next_back()
        .is_some_and(|ch| matches!(ch, '-' | '‐' | '‑'));
    ends_with_hyphen
        && (next.chars().next().is_some_and(char::is_lowercase)
            || lexical_line_hyphen(previous, next))
}

fn lexical_line_hyphen(previous: &str, next: &str) -> bool {
    let previous = previous.trim_end();
    let next = next.trim_start();
    let Some(left) = previous
        .strip_suffix(['-', '‐', '‑'])
        .and_then(|word| word.rsplit(|ch: char| !ch.is_alphabetic()).next())
    else {
        return false;
    };
    let Some(right) = next.split(|ch: char| !ch.is_alphabetic()).next() else {
        return false;
    };
    if left.is_empty() || right.is_empty() || !is_russian_word(left) || !is_russian_word(right) {
        return false;
    }

    let joined = format!("{left}{right}").to_lowercase();
    let hyphenated = format!("{left}-{right}").to_lowercase();
    let dictionary =
        RUSSIAN_DICTIONARY.get_or_init(|| Dictionary::new(RUSSIAN_AFFIXES, RUSSIAN_WORDS).ok());
    let Some(dictionary) = dictionary.as_ref() else {
        return true;
    };
    let joined_is_word = dictionary.check(&joined);
    let hyphenated_is_word = dictionary.check(&hyphenated);

    // Only remove the hyphen when the lexicon supports the joined form and
    // rejects the hyphenated form. Ambiguous and unknown forms retain it.
    preserve_russian_hyphen(joined_is_word, hyphenated_is_word)
}

fn preserve_russian_hyphen(joined_is_word: bool, hyphenated_is_word: bool) -> bool {
    !joined_is_word || hyphenated_is_word
}

fn is_russian_word(word: &str) -> bool {
    !word.is_empty()
        && word
            .chars()
            .all(|ch| matches!(ch, 'а'..='я' | 'А'..='Я' | 'ё' | 'Ё'))
}

fn discretionary_line_hyphen(previous: &str, next: &str) -> bool {
    if !hyphenated_line_continuation(previous, next) {
        return false;
    }

    !lexical_line_hyphen(previous, next)
}

fn body_text_size(pages: &[Vec<StyledLine>]) -> f32 {
    let mut sizes = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .map(|line| line.size)
        .collect::<Vec<_>>();
    sizes.sort_by(f32::total_cmp);
    let mut size_counts = Vec::<(f32, usize)>::new();
    for size in sizes {
        if let Some((_, count)) = size_counts
            .iter_mut()
            .find(|(known, _)| (size - *known).abs() < 0.5)
        {
            *count += 1;
        } else {
            size_counts.push((size, 1));
        }
    }
    size_counts
        .iter()
        .max_by(|(left_size, left_count), (right_size, right_count)| {
            left_count
                .cmp(right_count)
                .then_with(|| right_size.total_cmp(left_size))
        })
        .map(|(size, _)| *size)
        .unwrap_or(12.0)
        .max(1.0)
}

fn is_heading_candidate(line: &StyledLine, body_size: f32) -> bool {
    let text_length = line.text().chars().count();
    if text_length > 160 {
        return false;
    }

    let content_runs = line
        .runs
        .iter()
        .filter(|run| run.text.chars().any(|ch| !ch.is_whitespace()))
        .collect::<Vec<_>>();
    let fully_bold = !content_runs.is_empty() && content_runs.iter().all(|run| run.bold);
    let short_colon_heading = text_length <= 80 && line.text().trim_end().ends_with(':');
    let emphasized_heading = line.size >= body_size * 1.08 && (fully_bold || short_colon_heading);
    let prominent_and_isolated =
        line.size >= body_size * 1.35 && line.gap_before >= body_size * 1.5 && text_length <= 80;

    emphasized_heading || prominent_and_isolated
}

fn lowercase_prose_continuation_shape(previous: &StyledLine, next: &StyledLine) -> bool {
    let previous_text = previous.text();
    let previous_end = previous_text.trim_end_matches(|character: char| {
        character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let next_text = next.text();
    let Some(last_character) = previous_end.chars().next_back() else {
        return false;
    };
    let Some(first_character) = next_text.trim_start().chars().next() else {
        return false;
    };
    if matches!(last_character, '.' | '!' | '?' | '…') || !first_character.is_lowercase() {
        return false;
    }

    let similar_size = (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
    let compatible_position = (previous.left - next.left).abs() <= previous.size * 0.5;
    similar_size && compatible_position
}

fn lowercase_prose_continuation(previous: &StyledLine, next: &StyledLine) -> bool {
    let compatible_style = last_content_style(previous)
        .zip(first_content_style(next))
        .is_some_and(|(previous_style, next_style)| previous_style == next_style);
    lowercase_prose_continuation_shape(previous, next) && compatible_style
}

/// The first content line of a document has no preceding gap, so an opening
/// title is identified from its larger type and position instead of spacing.
fn is_opening_title_candidate(line: &StyledLine, body_size: f32, index: usize) -> bool {
    index == 0
        && (line.text().chars().count() <= 160
            || (line.text().trim_start().starts_with('[') && line.text().chars().count() <= 500))
        && line.size >= body_size * 1.35
}

fn is_opening_quote(character: char) -> bool {
    matches!(character, '«' | '„' | '“' | '‘' | '"' | '\'')
}

fn opening_quote_continues_unfinished_text(previous_text: &str, next_text: &str) -> bool {
    let previous_end = previous_text.trim_end_matches(|character: char| {
        character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let next_start = next_text.trim_start();
    let Some(first_character) = next_start.chars().next() else {
        return false;
    };

    is_opening_quote(first_character)
        && next_start
            .chars()
            .skip(1)
            .find(|character| !character.is_whitespace())
            .is_some_and(char::is_lowercase)
        && previous_end
            .chars()
            .next_back()
            .is_some_and(|character| !matches!(character, '.' | '!' | '?' | '…' | ':' | ';'))
}

fn opening_quote_uppercase_continues_unfinished_text(previous_text: &str, next_text: &str) -> bool {
    let previous_end = previous_text.trim_end_matches(|character: char| {
        character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let next_start = next_text.trim_start();
    let Some(opening_quote) = next_start.chars().next() else {
        return false;
    };
    let Some(first_quoted_character) = next_start
        .chars()
        .skip(1)
        .find(|character| !character.is_whitespace())
    else {
        return false;
    };

    is_opening_quote(opening_quote)
        && first_quoted_character.is_uppercase()
        && previous_end
            .chars()
            .next_back()
            .is_some_and(|character| !matches!(character, '.' | '!' | '?' | '…' | ':' | ';'))
}

fn has_unclosed_parenthesis(text: &str) -> bool {
    let mut depth = 0usize;
    for character in text.chars() {
        match character {
            '(' => depth += 1,
            ')' => depth = depth.saturating_sub(1),
            _ => {}
        }
    }
    depth > 0
}

fn has_unclosed_guillemet(text: &str) -> bool {
    let mut depth = 0usize;
    for character in text.chars() {
        match character {
            '«' => depth += 1,
            '»' => depth = depth.saturating_sub(1),
            _ => {}
        }
    }
    depth > 0
}

fn ends_with_genitive_modifier(text: &str) -> bool {
    let last_word = text
        .split_whitespace()
        .next_back()
        .unwrap_or_default()
        .trim_matches(|character: char| !character.is_alphabetic())
        .to_lowercase();
    last_word.ends_with("ого") || last_word.ends_with("его")
}

/// A page ending in a masculine modifier, an honorific abbreviation, and an
/// instrumental personal name is still waiting for its noun (for example,
/// "в упомянутом ув. Петром Риме").
fn ends_with_honorific_modifier_phrase(text: &str) -> bool {
    let words = text.split_whitespace().collect::<Vec<_>>();
    if words.len() < 3 {
        return false;
    }

    let modifier = words[words.len() - 3]
        .trim_matches(|character: char| !character.is_alphabetic())
        .to_lowercase();
    let honorific = words[words.len() - 2]
        .trim_matches(|character: char| !character.is_alphabetic())
        .to_lowercase();
    let name = words[words.len() - 1].trim_matches(|character: char| !character.is_alphabetic());
    let name_first = name.chars().next();
    let name = name.to_lowercase();

    honorific == "ув"
        && (modifier.ends_with("ом") || modifier.ends_with("ем"))
        && name_first.is_some_and(char::is_uppercase)
        && (name.ends_with("ом") || name.ends_with("ем"))
}

fn is_capitalized_name_part(token: &str) -> bool {
    let token = token.trim_matches(|character: char| {
        !character.is_alphabetic() && !matches!(character, '-' | '\'' | '’')
    });
    let mut characters = token.chars();
    characters.next().is_some_and(char::is_uppercase)
        && characters.any(char::is_lowercase)
        && characters
            .all(|character| character.is_alphabetic() || matches!(character, '-' | '\'' | '’'))
}

fn capitalized_name_parts_at_end(text: &str) -> usize {
    text.split_whitespace()
        .rev()
        .take_while(|word| is_capitalized_name_part(word))
        .count()
}

fn capitalized_name_parts_at_start(text: &str) -> usize {
    text.split_whitespace()
        .take_while(|word| is_capitalized_name_part(word))
        .count()
}

fn proper_name_continues_across_page(previous: &str, next: &str) -> bool {
    let trailing_name_parts = capitalized_name_parts_at_end(previous);
    let leading_name_parts = capitalized_name_parts_at_start(next);

    trailing_name_parts > 0 && leading_name_parts > 0
}

fn page_boundary_continues(previous: &StyledLine, next: &StyledLine, body_size: f32) -> bool {
    page_boundary_continues_with_position(previous, next, body_size, true)
}

fn page_boundary_quote_continues(previous: &StyledLine, next: &StyledLine, body_size: f32) -> bool {
    page_boundary_continues_with_position(previous, next, body_size, false)
}

fn page_boundary_continues_with_position(
    previous: &StyledLine,
    next: &StyledLine,
    body_size: f32,
    require_compatible_position: bool,
) -> bool {
    let previous_text = previous.text();
    let next_text = next.text();
    let previous_end = previous_text.trim_end_matches(|ch: char| {
        ch.is_whitespace() || matches!(ch, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let Some(last_char) = previous_end.chars().next_back() else {
        return false;
    };
    let abbreviation_continuation = abbreviation_continues(&previous_text, &next_text);
    if matches!(last_char, '.' | '!' | '?' | '…' | ':' | ';') && !abbreviation_continuation {
        return false;
    }
    let Some(first_char) = next_text.trim_start().chars().next() else {
        return false;
    };
    // A leading em dash can continue unfinished prose across a page break
    // (for example, an inserted parenthetical or explanatory phrase).
    let em_dash_continuation = first_char == '—';
    let continuation_char = if first_char == '(' {
        next_text
            .trim_start()
            .strip_prefix('(')
            .and_then(|text| text.trim_start().chars().next())
    } else {
        Some(first_char)
    };
    let hyphenated_continuation = hyphenated_line_continuation(&previous_text, &next_text);
    let lowercase_continuation = continuation_char.is_some_and(char::is_lowercase);
    let lowercase_prose_continuation = lowercase_prose_continuation(previous, next);
    let quoted_continuation = opening_quote_continues_unfinished_text(&previous_text, &next_text);
    let quoted_uppercase_continuation =
        opening_quote_uppercase_continues_unfinished_text(&previous_text, &next_text);
    let proper_name_continuation = proper_name_continues_across_page(&previous_text, &next_text);
    let uppercase_continuation = continuation_char.is_some_and(char::is_uppercase)
        && (has_unclosed_parenthesis(&previous_text)
            || has_unclosed_guillemet(&previous_text)
            || previous_end.to_lowercase().ends_with("группы")
            || previous_end.to_lowercase().ends_with("бояться")
            || ends_with_genitive_modifier(previous_end)
            || ends_with_honorific_modifier_phrase(previous_end)
            || proper_name_continuation);
    if (!lowercase_continuation
        && !uppercase_continuation
        && !abbreviation_continuation
        && !em_dash_continuation
        && !quoted_continuation
        && !quoted_uppercase_continuation
        && !hyphenated_continuation)
        || is_heading_candidate(previous, body_size)
        || (is_heading_candidate(next, body_size)
            && !lowercase_prose_continuation
            && !quoted_uppercase_continuation)
    {
        return false;
    }

    let similar_size = (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
    let matching_style = last_content_style(previous).is_some_and(|before| {
        first_content_style(next) == Some(before)
            || next
                .runs
                .iter()
                .filter(|run| !run.text.trim().is_empty())
                .any(|run| (run.bold, run.italic) == before)
    });
    let compatible_position = (previous.left - next.left).abs() <= previous.size * 0.5;
    similar_size && matching_style && (!require_compatible_position || compatible_position)
}

fn abbreviation_continues(previous: &str, next: &str) -> bool {
    let previous = previous
        .trim_end_matches(|character: char| {
            character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
        })
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .to_lowercase();
    let Some(abbreviation) = PROSE_ABBREVIATIONS.iter().find(|abbreviation| {
        previous
            .strip_suffix(**abbreviation)
            .is_some_and(|prefix| prefix.chars().next_back().is_none_or(char::is_whitespace))
    }) else {
        return false;
    };
    let Some(first_next) = next.trim_start().chars().next() else {
        return false;
    };

    first_next.is_lowercase() || (*abbreviation == "ув." && first_next.is_uppercase())
}

fn large_gap_continues_sentence(previous: &StyledLine, next: &StyledLine) -> bool {
    if lowercase_prose_continuation(previous, next) {
        return true;
    }

    let previous_text = previous.text();
    let next_text = next.text();
    let previous_end = previous_text.trim_end();
    let Some(first_char) = next_text.trim_start().chars().next() else {
        return false;
    };

    let continues_after_punctuation = previous_end
        .chars()
        .next_back()
        .is_some_and(|last_char| matches!(last_char, ',' | ';' | ':'))
        && first_char.is_lowercase();
    let continues_after_abbreviation = abbreviation_continues(&previous_text, &next_text);
    let continues_before_quote =
        opening_quote_continues_unfinished_text(&previous_text, &next_text);
    if !continues_after_punctuation && !continues_after_abbreviation && !continues_before_quote {
        return false;
    }

    let similar_size = (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
    let matching_style = last_content_style(previous)
        .zip(first_content_style(next))
        .is_some_and(|(before, after)| before == after);
    let compatible_position = (previous.left - next.left).abs() <= previous.size * 0.5;
    similar_size && matching_style && compatible_position
}

fn large_gap_starts_paragraph(previous: &StyledLine, next: &StyledLine) -> bool {
    next.gap_before > next.size.max(previous.size) * 1.8
        && !large_gap_continues_sentence(previous, next)
}

fn pages_to_text(pages: &[Vec<StyledLine>]) -> String {
    let body_size = body_text_size(pages);
    let mut text = String::new();
    let mut previous_page_last: Option<&StyledLine> = None;
    for page in pages {
        let lines = page
            .iter()
            .filter(|line| !line.text().trim().is_empty())
            .collect::<Vec<_>>();
        let Some(first) = lines.first() else {
            previous_page_last = None;
            continue;
        };
        if let Some(previous) = previous_page_last
            && !text.is_empty()
        {
            let separator = if page_boundary_continues(previous, first, body_size) {
                "\n"
            } else {
                "\n\n"
            };
            if hyphenated_line_continuation(&previous.text(), &first.text()) {
                if discretionary_line_hyphen(&previous.text(), &first.text()) {
                    remove_line_ending_hyphen(&mut text);
                }
            } else {
                text.push_str(separator);
            }
        }
        if !text.is_empty() && previous_page_last.is_none() {
            text.push_str("\n\n");
        }
        for (index, line) in lines.iter().enumerate() {
            if index > 0 {
                let previous = lines[index - 1];
                if hyphenated_line_continuation(&previous.text(), &line.text()) {
                    if discretionary_line_hyphen(&previous.text(), &line.text()) {
                        remove_line_ending_hyphen(&mut text);
                    }
                } else if lowercase_prose_continuation(previous, line) {
                    text.push(' ');
                } else if large_gap_starts_paragraph(previous, line) {
                    text.push_str("\n\n");
                } else {
                    text.push('\n');
                }
            }
            text.push_str(&line.text());
        }
        previous_page_last = lines.last().copied();
    }
    text
}

fn merge_wrapped_title_lines(pages: &mut [Vec<StyledLine>]) {
    let all_lines = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .collect::<Vec<_>>();
    if all_lines.is_empty() {
        return;
    }

    let mut sizes = all_lines.iter().map(|line| line.size).collect::<Vec<_>>();
    sizes.sort_by(f32::total_cmp);
    let mut size_counts = Vec::<(f32, usize)>::new();
    for size in sizes {
        if let Some((_, count)) = size_counts
            .iter_mut()
            .find(|(known, _)| (size - *known).abs() < 0.5)
        {
            *count += 1;
        } else {
            size_counts.push((size, 1));
        }
    }
    let body_size = size_counts
        .iter()
        .map(|(size, _)| *size)
        .min_by(f32::total_cmp)
        .unwrap_or(12.0)
        .max(1.0);

    for page in pages {
        let mut line_index = 0;
        while line_index + 1 < page.len() {
            let previous = &page[line_index];
            let next = &page[line_index + 1];
            let title_continuation = previous.text().trim_start().starts_with('[');
            let opening_title_continuation =
                line_index == 0 && is_opening_title_candidate(previous, body_size, line_index);
            let is_heading_sized = |line: &StyledLine| {
                (line.text().chars().count() <= 160
                    || (title_continuation && line.text().chars().count() <= 500))
                    && line.size >= body_size * 1.08
            };
            let similar_size =
                (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
            let tight_leading = next.gap_before <= previous.size * 1.55;
            let matching_style = last_content_style(previous)
                .zip(first_content_style(next))
                .is_some_and(|(before, after)| before == after);
            if !(is_heading_sized(previous)
                && is_heading_sized(next)
                && similar_size
                && tight_leading
                && (matching_style || title_continuation || opening_title_continuation))
            {
                line_index += 1;
                continue;
            }

            let next = page.remove(line_index + 1);
            let previous = &mut page[line_index];
            push_line_separator(&mut previous.runs, &next.runs);
            append_runs(&mut previous.runs, &next.runs);
            previous.size = previous.size.max(next.size);
            previous.quote_member |= next.quote_member;
        }
    }
}

fn strip_sponsr_preamble(page: &mut Vec<StyledLine>) {
    let Some(masthead_index) = page
        .iter()
        .take(6)
        .position(|line| line.text().trim().to_lowercase().replace('ё', "е") == "sponsr")
    else {
        return;
    };
    let body_size = page
        .iter()
        .filter(|line| line.text().chars().count() >= 40)
        .map(|line| line.size)
        .min_by(f32::total_cmp)
        .or_else(|| page.iter().map(|line| line.size).min_by(f32::total_cmp))
        .unwrap_or(12.0);
    let Some(title_index) =
        page.iter()
            .enumerate()
            .skip(masthead_index + 1)
            .find_map(|(index, line)| {
                let text = line.text();
                let is_title = text.chars().count() >= 24
                    && (line.size >= body_size * 1.45 || text.trim_start().starts_with('['));
                is_title.then_some(index)
            })
    else {
        return;
    };
    if title_index > 0 {
        page.drain(..title_index);
    }
}

fn strip_crimsonanalytics_preamble(page: &mut Vec<StyledLine>) {
    let branding_end = (0..page.len().min(8)).find_map(|start| {
        (1..=3).find_map(|width| {
            let end = (start + width).min(page.len());
            let text = page[start..end]
                .iter()
                .map(StyledLine::text)
                .collect::<Vec<_>>()
                .join(" ")
                .to_lowercase()
                .replace(['–', '—', '−'], "-");
            (text.contains("кримсон аналитика") && text.contains("crimsonanalytics")).then_some(end)
        })
    });
    let Some(branding_end) = branding_end else {
        return;
    };

    let Some(title_index) = page
        .iter()
        .enumerate()
        .skip(branding_end)
        .find_map(|(index, line)| {
            let text = line.text();
            (text.trim_start().starts_with('[') && text.chars().count() >= 24).then_some(index)
        })
    else {
        return;
    };
    let metadata = page[branding_end..title_index]
        .iter()
        .map(StyledLine::text)
        .collect::<Vec<_>>()
        .join(" ");
    let lower_metadata = metadata.to_lowercase();
    let has_reading_duration = lower_metadata
        .split_whitespace()
        .any(|part| part.parse::<u32>().is_ok())
        && ["минута", "минуты", "минут", "час", "часа", "часов"]
            .iter()
            .any(|unit| lower_metadata.contains(unit));
    if !has_publication_timestamp(&metadata) || !has_reading_duration {
        return;
    }

    page.drain(..title_index);
}

fn strip_sponsr_branding(pages: &mut [Vec<StyledLine>]) {
    for page in pages {
        page.retain(|line| !is_sponsr_branding_line(&line.text()));
    }
}

fn is_sponsr_branding_line(text: &str) -> bool {
    let normalized = text
        .trim()
        .to_lowercase()
        .replace(['\u{2013}', '\u{2014}', '\u{2212}'], "-")
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ");
    normalized == "кримсон аналитика - crimsonanalytics"
}

#[cfg(test)]
fn lines_to_html(pages: &[Vec<StyledLine>]) -> String {
    let page_images = vec![Vec::new(); pages.len()];
    lines_and_images_to_html(pages, &page_images)
}

#[derive(Clone, Copy)]
enum QuoteSpanEvent {
    Line { page: usize, line: usize },
    Image { page: usize, image: usize },
}

fn expand_quote_spans(pages: &mut [Vec<StyledLine>], page_images: &mut [Vec<PositionedImage>]) {
    let mut events = Vec::new();
    for (page_index, page) in pages.iter().enumerate() {
        let mut images = (0..page_images[page_index].len()).collect::<Vec<_>>();
        images.sort_by(|left, right| {
            match (
                page_images[page_index][*left].y,
                page_images[page_index][*right].y,
            ) {
                (Some(left_y), Some(right_y)) => right_y.total_cmp(&left_y),
                (Some(_), None) => std::cmp::Ordering::Less,
                (None, Some(_)) => std::cmp::Ordering::Greater,
                (None, None) => std::cmp::Ordering::Equal,
            }
        });
        let mut next_image = 0;
        for (line_index, line) in page
            .iter()
            .enumerate()
            .filter(|(_, line)| !line.text().trim().is_empty())
        {
            while images
                .get(next_image)
                .and_then(|image| page_images[page_index][*image].y)
                .is_some_and(|image_y| image_y >= line.y)
            {
                events.push(QuoteSpanEvent::Image {
                    page: page_index,
                    image: images[next_image],
                });
                next_image += 1;
            }
            events.push(QuoteSpanEvent::Line {
                page: page_index,
                line: line_index,
            });
        }
        while next_image < images.len() {
            events.push(QuoteSpanEvent::Image {
                page: page_index,
                image: images[next_image],
            });
            next_image += 1;
        }
    }

    let marker_events = events
        .iter()
        .enumerate()
        .filter_map(|(event_index, event)| match *event {
            QuoteSpanEvent::Line { page, line } if pages[page][line].quote_member => {
                Some(event_index)
            }
            _ => None,
        })
        .collect::<Vec<_>>();
    if marker_events.is_empty() {
        return;
    }

    let mut spans = Vec::new();
    let mut span_start = marker_events[0];
    let mut previous_marker = marker_events[0];
    for &marker in &marker_events[1..] {
        let between_markers = &events[previous_marker + 1..marker];
        let intervening_text_lines = between_markers
            .iter()
            .filter(|event| match **event {
                QuoteSpanEvent::Line { page, line } => !pages[page][line].quote_member,
                QuoteSpanEvent::Image { .. } => false,
            })
            .count();
        let has_intervening_image = between_markers
            .iter()
            .any(|event| matches!(event, QuoteSpanEvent::Image { .. }));
        if intervening_text_lines > 1 || (intervening_text_lines == 1 && !has_intervening_image) {
            spans.push((span_start, previous_marker));
            span_start = marker;
        }
        previous_marker = marker;
    }
    spans.push((span_start, previous_marker));

    for (start, end) in spans {
        for event in &events[start..=end] {
            match *event {
                QuoteSpanEvent::Line { page, line } => pages[page][line].quote_member = true,
                QuoteSpanEvent::Image { page, image } => {
                    page_images[page][image].quote_member = true
                }
            }
        }
    }
}

fn lines_and_images_to_html(
    pages: &[Vec<StyledLine>],
    page_images: &[Vec<PositionedImage>],
) -> String {
    let mut grouped_pages = pages.to_vec();
    merge_wrapped_title_lines(&mut grouped_pages);
    let pages = grouped_pages.as_slice();
    let all_lines = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .collect::<Vec<_>>();
    if all_lines.is_empty() {
        return String::new();
    }

    let body_size = body_text_size(pages);
    let headings = HeadingInfo::new(&all_lines, body_size);
    let mut builder = PageBlockBuilder::default();
    for (index, page) in pages.iter().enumerate() {
        builder.process_page(
            page,
            page_images.get(index).map(Vec::as_slice).unwrap_or(&[]),
            body_size,
            &headings,
        );
    }
    builder.flush_paragraph();
    render_document_blocks(&builder.blocks)
}

type HtmlBlock = (String, Vec<StyledRun>, bool);

struct HeadingInfo {
    candidates: Vec<usize>,
    sizes: Vec<f32>,
    title: Option<usize>,
}

impl HeadingInfo {
    fn new(lines: &[&StyledLine], body_size: f32) -> Self {
        let candidates = lines
            .iter()
            .enumerate()
            .filter(|(index, line)| {
                let continues_prose = index
                    .checked_sub(1)
                    .and_then(|previous| lines.get(previous))
                    .is_some_and(|previous| {
                        !is_heading_candidate(previous, body_size)
                            && lowercase_prose_continuation_shape(previous, line)
                    });
                !is_literal_markdown_disclaimer(line)
                    && !continues_prose
                    && (is_heading_candidate(line, body_size)
                        || is_opening_title_candidate(line, body_size, *index))
            })
            .map(|(index, _)| index)
            .collect::<Vec<_>>();
        let title = candidates.first().copied();
        let mut sizes = candidates
            .iter()
            .filter(|index| Some(**index) != title)
            .map(|index| lines[*index].size)
            .collect::<Vec<_>>();
        sizes.sort_by(|a, b| b.total_cmp(a));
        sizes.dedup_by(|a, b| (*a - *b).abs() < 0.5);
        Self {
            candidates,
            sizes,
            title,
        }
    }

    fn tag(&self, index: usize, line: &StyledLine) -> Option<&'static str> {
        if self.title == Some(index) {
            return Some("h2");
        }
        if !self.candidates.contains(&index) {
            return None;
        }
        match self
            .sizes
            .iter()
            .position(|size| (line.size - *size).abs() < 0.5)
        {
            Some(0) => Some("h3"),
            _ => Some("b"),
        }
    }
}

#[derive(Default)]
struct PageBlockBuilder {
    blocks: Vec<HtmlBlock>,
    paragraph: Vec<StyledRun>,
    paragraph_quote: bool,
    quote_left: Option<f32>,
    global_index: usize,
    previous_page_last: Option<StyledLine>,
}

impl PageBlockBuilder {
    fn flush_paragraph(&mut self) {
        if !self.paragraph.is_empty() {
            self.blocks.push((
                "p".to_owned(),
                std::mem::take(&mut self.paragraph),
                self.paragraph_quote,
            ));
        }
    }

    fn push_image(&mut self, image: &PositionedImage) {
        self.blocks.push((
            "img".to_owned(),
            vec![StyledRun {
                text: image.html.clone(),
                bold: false,
                italic: false,
            }],
            image.quote_member || self.quote_left.is_some(),
        ));
    }

    fn process_page(
        &mut self,
        page: &[StyledLine],
        page_images: &[PositionedImage],
        body_size: f32,
        headings: &HeadingInfo,
    ) {
        let mut images = page_images.to_vec();
        images.sort_by(|left, right| compare_image_y(left.y, right.y));
        let lines = page
            .iter()
            .filter(|line| !line.text().trim().is_empty())
            .collect::<Vec<_>>();
        let Some(first) = lines.first() else {
            self.flush_paragraph();
            for image in &images {
                self.push_image(image);
            }
            self.previous_page_last = None;
            return;
        };
        let base_left = lines
            .iter()
            .map(|line| line.left)
            .min_by(f32::total_cmp)
            .unwrap_or(0.0);
        let quote_continues = first.left >= base_left + 5.0
            && self
                .previous_page_last
                .as_ref()
                .is_some_and(|previous| page_boundary_quote_continues(previous, first, body_size));
        let continues = quote_continues
            || self
                .previous_page_last
                .as_ref()
                .is_some_and(|previous| page_boundary_continues(previous, first, body_size));
        if quote_continues && !self.paragraph.is_empty() {
            self.paragraph_quote = true;
        }
        if !continues {
            self.flush_paragraph();
        }
        self.process_page_lines(&lines, &images, base_left, continues, headings);
        self.previous_page_last = lines.last().map(|line| (*line).clone());
    }

    fn process_page_lines(
        &mut self,
        lines: &[&StyledLine],
        images: &[PositionedImage],
        base_left: f32,
        continues: bool,
        headings: &HeadingInfo,
    ) {
        let mut next_image = 0;
        let mut previous_line = None;
        for (position, line) in lines.iter().enumerate() {
            while images
                .get(next_image)
                .and_then(|image| image.y)
                .is_some_and(|y| y >= line.y)
            {
                self.flush_paragraph();
                self.push_image(&images[next_image]);
                next_image += 1;
            }
            self.process_line(
                line,
                position == 0 && continues,
                base_left,
                headings,
                previous_line,
            );
            previous_line = Some(*line);
        }
        while next_image < images.len() {
            self.flush_paragraph();
            self.push_image(&images[next_image]);
            next_image += 1;
        }
    }

    fn process_line(
        &mut self,
        line: &StyledLine,
        continues_quote: bool,
        base_left: f32,
        headings: &HeadingInfo,
        previous: Option<&StyledLine>,
    ) {
        if line.left >= base_left + 5.0 {
            self.quote_left = Some(line.left);
        } else if !continues_quote && self.quote_left.is_some_and(|left| line.left < left - 2.0) {
            self.quote_left = None;
        }
        let in_quote = line.quote_member || self.quote_left.is_some();
        let index = self.global_index;
        self.global_index += 1;
        if is_literal_markdown_disclaimer(line) {
            self.flush_paragraph();
            let mut runs = line.runs.clone();
            for run in &mut runs {
                run.bold = true;
            }
            self.blocks.push(("p".to_owned(), runs, in_quote));
            return;
        }
        if let Some(tag) = headings.tag(index, line) {
            self.flush_paragraph();
            self.blocks
                .push((tag.to_owned(), line.runs.clone(), in_quote));
            return;
        }
        let hyphenated =
            previous.is_some_and(|prior| hyphenated_line_continuation(&prior.text(), &line.text()));
        let paragraph_break =
            previous.is_some_and(|prior| large_gap_starts_paragraph(prior, line)) && !hyphenated;
        if !self.paragraph.is_empty() && (paragraph_break || self.paragraph_quote != in_quote) {
            self.flush_paragraph();
        }
        if self.paragraph.is_empty() {
            self.paragraph_quote = in_quote;
        }
        push_line_separator(&mut self.paragraph, &line.runs);
        append_runs(&mut self.paragraph, &line.runs);
    }
}

fn compare_image_y(left: Option<f32>, right: Option<f32>) -> std::cmp::Ordering {
    match (left, right) {
        (Some(left), Some(right)) => right.total_cmp(&left),
        (Some(_), None) => std::cmp::Ordering::Less,
        (None, Some(_)) => std::cmp::Ordering::Greater,
        (None, None) => std::cmp::Ordering::Equal,
    }
}

fn render_document_blocks(blocks: &[HtmlBlock]) -> String {
    let mut output = Vec::new();
    let mut index = 0;
    while index < blocks.len() {
        let (tag, runs, in_quote) = &blocks[index];
        if tag == "img" {
            if let Some(image) = runs.first() {
                output.push(image.text.clone());
            }
            index += 1;
        } else if *in_quote {
            output.push(render_quote_blocks(blocks, &mut index));
        } else {
            output.push(render_heading_or_block(tag, runs));
            index += 1;
        }
    }
    output.join("\n")
}

fn render_quote_blocks(blocks: &[HtmlBlock], index: &mut usize) -> String {
    let mut quote = Vec::new();
    while *index < blocks.len() && blocks[*index].2 {
        let (tag, runs, _) = &blocks[*index];
        quote.push(if tag == "img" {
            runs.first()
                .map(|image| image.text.clone())
                .unwrap_or_default()
        } else {
            render_heading_or_block(tag, runs)
        });
        *index += 1;
    }
    format!("<blockquote>{}</blockquote>", quote.join("\n"))
}

fn render_heading_or_block(tag: &str, runs: &[StyledRun]) -> String {
    if tag == "b" {
        let body_runs = runs
            .iter()
            .cloned()
            .map(|mut run| {
                run.bold = false;
                run
            })
            .collect::<Vec<_>>();
        format!("<p><b>{}</b></p>", styled_runs_html(&body_runs))
    } else {
        format!("<{tag}>{}</{tag}>", styled_runs_html(runs))
    }
}

fn is_literal_markdown_disclaimer(line: &StyledLine) -> bool {
    line.text().trim() == LITERAL_MARKDOWN_DISCLAIMER
}

pub fn classify_promotion(filename: &str, first_page: &str) -> &'static str {
    let name = filename.to_lowercase().replace('ё', "е");
    let page = first_page.to_lowercase().replace('ё', "е");
    let explicit_signals = [
        "если вы еще не в клубе",
        "рекламный материал",
        "реклама",
        "join the club",
        "subscribe now",
    ];
    if explicit_signals
        .iter()
        .any(|signal| name.contains(signal) || page.contains(signal))
    {
        "promotional"
    } else {
        "publish"
    }
}

#[cfg(test)]
mod tests {
    use super::{
        PositionedImage, RUSSIAN_AFFIXES, RUSSIAN_DICTIONARY, RUSSIAN_WORDS, STANDARD, StyledLine,
        StyledRun, cache_fingerprint, discretionary_line_hyphen, expand_quote_spans, extract_pdf,
        filename_display_title, finalize_pages, finalize_pages_with_images, html_to_markdown,
        inline_jpeg_image_html, is_safe_inline_jpeg_image_markup, is_skladchik_banner,
        is_skladchik_promotion, is_skladchik_purchase_promotion, is_xml_10_char,
        large_gap_continues_sentence, lexical_line_hyphen, lines_and_images_to_html, lines_to_html,
        normalize_article_heading_html, normalize_text, optimize_pdf_image, pages_to_text,
        preserve_russian_hyphen, push_styled_char, remove_snmi_publication_timestamp,
        strip_page_label_lines, strip_page_labels_by_content_position, strip_sponsr_branding,
        strip_sponsr_preamble, text_lines_to_styled_lines, text_to_safe_html,
    };
    use base64::Engine as _;
    use pdf_oxide::extractors::{ColorSpace, ImageData, PdfImage, PixelFormat};
    use pdf_oxide::geometry::Rect;
    use pdf_oxide::layout::{FontWeight, TextChar, TextLine, Word};

    use rand::{Rng, RngCore, SeedableRng, rngs::StdRng};
    use spellbook::Dictionary;

    const AD: &str = "skladchik.ORG\nТы еще\nне в Клубе?\nЧто такое Клуб «Складчик»?";

    #[test]
    fn crop_region_maps_to_a_media_relative_rect() {
        let media = (0.0, 0.0, 595.0, 842.0);
        assert_eq!(
            super::crop_region_pt(media, (10.0, 20.0, 110.0, 220.0)),
            Some((10.0, 20.0, 100.0, 200.0))
        );
    }

    #[test]
    fn crop_region_subtracts_a_shifted_media_origin() {
        let media = (18.0, 24.0, 577.0, 818.0);
        assert_eq!(
            super::crop_region_pt(media, (28.0, 44.0, 128.0, 244.0)),
            Some((10.0, 20.0, 100.0, 200.0))
        );
    }

    #[test]
    fn crop_region_rejects_empty_inverted_or_non_finite_rects() {
        let media = (0.0, 0.0, 595.0, 842.0);
        assert_eq!(
            super::crop_region_pt(media, (10.0, 20.0, 10.0, 220.0)),
            None
        );
        assert_eq!(
            super::crop_region_pt(media, (10.0, 220.0, 110.0, 20.0)),
            None
        );
        assert_eq!(
            super::crop_region_pt(media, (f32::NAN, 20.0, 110.0, 220.0)),
            None
        );
    }

    #[test]
    fn render_budget_rejects_oversized_and_non_finite_pages() {
        assert!(super::render_budget_allows_page((0.0, 0.0, 595.0, 842.0)));
        assert!(!super::render_budget_allows_page((
            0.0, 0.0, 12_608.0, 16_806.0
        )));
        assert!(!super::render_budget_allows_page((
            f32::NAN,
            0.0,
            595.0,
            842.0
        )));
    }

    #[test]
    fn removes_only_a_leading_timestamp_from_snmi_named_pdfs() {
        let filename = "2026-12-04 [skladchik.org].pdf";
        let mut extracted = super::ExtractedText {
            full_text: "04.12.2026 12:12\n\nArticle title\n\nBody dated 03.12.2026 09:15".into(),
            html: "<img src=\"data:image/jpeg;base64,AQID\" alt=\"\" width=\"1\" height=\"1\">\n<p>04.12.2026 12:12</p>\n<h2>Article title</h2>\n<p>Body dated 03.12.2026 09:15</p>".into(),
            markdown: "04.12.2026 12:12\n\n## Article title\n\nBody dated 03.12.2026 09:15".into(),
            first_page: "04.12.2026 12:12\nArticle title\nBody dated 03.12.2026 09:15".into(),
            page_count: 1,
        };

        remove_snmi_publication_timestamp(filename, &mut extracted);

        assert_eq!(
            extracted.full_text,
            "Article title\n\nBody dated 03.12.2026 09:15"
        );
        assert_eq!(
            extracted.first_page,
            "Article title\nBody dated 03.12.2026 09:15"
        );
        assert_eq!(
            extracted.html,
            "<img src=\"data:image/jpeg;base64,AQID\" alt=\"\" width=\"1\" height=\"1\">\n<h2>Article title</h2>\n<p>Body dated 03.12.2026 09:15</p>"
        );
        assert!(!extracted.markdown.contains("04.12.2026 12:12"));
        assert!(extracted.markdown.contains("Article title"));
        assert!(extracted.markdown.contains("Body dated 03.12.2026 09:15"));
    }

    #[test]
    fn preserves_timestamps_for_non_snmi_filenames_and_inside_content() {
        let mut non_snmi = super::ExtractedText {
            full_text: "04.12.2026 12:12\n\nArticle title".into(),
            html: "<p>04.12.2026 12:12</p>\n<p>Article title</p>".into(),
            markdown: "04.12.2026 12:12\n\nArticle title".into(),
            first_page: "04.12.2026 12:12\nArticle title".into(),
            page_count: 1,
        };
        let original_html = non_snmi.html.clone();
        remove_snmi_publication_timestamp(
            "2026.12.04 123456 [Publication] [skladchik.org].pdf",
            &mut non_snmi,
        );
        assert_eq!(non_snmi.full_text, "04.12.2026 12:12\n\nArticle title");
        assert_eq!(non_snmi.html, original_html);

        let mut inline = super::ExtractedText {
            full_text: "Article title\n\nPublished 04.12.2026 12:12".into(),
            html: "<h2>Article title</h2>\n<p>Published 04.12.2026 12:12</p>".into(),
            markdown: String::new(),
            first_page: "Article title\nPublished 04.12.2026 12:12".into(),
            page_count: 1,
        };
        let original = inline.full_text.clone();
        remove_snmi_publication_timestamp("2026-12-04 [skladchik.org].pdf", &mut inline);
        assert_eq!(inline.full_text, original);
        assert!(inline.html.contains("Published 04.12.2026 12:12"));
    }

    #[test]
    fn positions_images_between_page_text_lines_by_vertical_bounds() {
        let mut earlier = line("Earlier", 12.0);
        earlier.y = 200.0;
        let mut later = line("Later", 12.0);
        later.y = 100.0;
        let pages = vec![vec![earlier, later]];
        let html = lines_and_images_to_html(
            &pages,
            &[vec![PositionedImage {
                y: Some(150.0),
                html: "<img src=\"data:image/jpeg;base64,between\" alt=\"\">".into(),

                quote_member: false,
            }]],
        );
        assert!(
            html.find("Earlier").unwrap() < html.find("between").unwrap()
                && html.find("between").unwrap() < html.find("Later").unwrap(),
            "{html}"
        );
    }

    #[test]
    fn keeps_positioned_image_inside_one_blockquote() {
        let mut body = line("Ordinary text before the quote.", 12.0);
        body.y = 400.0;
        let mut quote_start = line("Quoted text before the figure,", 12.0);
        quote_start.left = 60.0;
        quote_start.y = 300.0;
        let mut quote_end = line("and quoted text after it.", 12.0);
        quote_end.left = 60.0;
        quote_end.y = 100.0;
        let html = lines_and_images_to_html(
            &[vec![body, quote_start, quote_end]],
            &[vec![PositionedImage {
                y: Some(200.0),
                html: "<img src=\"data:image/jpeg;base64,quoted\" alt=\"\">".into(),

                quote_member: false,
            }]],
        );

        assert!(
            html.contains(
                "<blockquote><p>Quoted text before the figure,</p>\n<img src=\"data:image/jpeg;base64,quoted\" alt=\"\">\n<p>and quoted text after it.</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.find("Ordinary text before").unwrap() < html.find("<blockquote>").unwrap());
    }

    #[test]
    fn expands_orange_quote_markers_over_intervening_paragraphs_and_images() {
        let mut quote_start = line("Goldman Sachs: We expect prices to rise,", 12.0);
        quote_start.left = 75.0;
        quote_start.y = 400.0;
        quote_start.quote_member = true;
        let mut intervening_first = line("The first ordinary-aligned paragraph.", 12.0);
        intervening_first.left = 75.0;
        intervening_first.y = 350.0;
        intervening_first.gap_before = 32.0;
        let mut quote_end = line("continuing to the final quoted sentence.", 12.0);
        quote_end.left = 75.0;
        quote_end.y = 300.0;
        quote_end.gap_before = 32.0;
        quote_end.quote_member = true;
        let mut body_after = line("Ordinary text after the quote.", 12.0);
        body_after.y = 250.0;
        body_after.gap_before = 32.0;
        let mut pages = vec![vec![quote_start, intervening_first, quote_end, body_after]];
        let mut page_images = vec![vec![PositionedImage {
            y: Some(325.0),
            html: "<img src=\"data:image/jpeg;base64,chart\" alt=\"\">".into(),
            quote_member: false,
        }]];

        expand_quote_spans(&mut pages, &mut page_images);
        let html = lines_and_images_to_html(&pages, &page_images);

        assert!(
            html.contains(
                "<blockquote><p>Goldman Sachs: We expect prices to rise,</p>\n<p>The first ordinary-aligned paragraph.</p>\n<img src=\"data:image/jpeg;base64,chart\" alt=\"\">\n<p>continuing to the final quoted sentence.</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.contains("</blockquote>\n<p>Ordinary text after the quote.</p>"));
    }

    #[test]
    fn preserves_quote_across_page_continuation_and_closes_at_body_alignment() {
        let mut body_before = line("Ordinary text before the quote.", 12.0);
        body_before.y = 400.0;
        let mut quote_before_page_break = line("Quoted passage begins,", 12.0);
        quote_before_page_break.left = 60.0;
        quote_before_page_break.y = 300.0;
        let mut quote_after_page_break = line("continues on the next page.", 12.0);
        quote_after_page_break.left = 54.0;
        quote_after_page_break.y = 400.0;
        let mut body_after = line("Ordinary text after the quote.", 12.0);
        body_after.y = 300.0;
        let html = lines_to_html(&[
            vec![body_before, quote_before_page_break],
            vec![quote_after_page_break, body_after],
        ]);

        assert!(
            html.contains(
                "<blockquote><p>Quoted passage begins, continues on the next page.</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.contains("</blockquote>\n<p>Ordinary text after the quote.</p>"));
    }

    #[test]
    fn backfills_quote_to_unindented_text_before_indented_page_continuation() {
        let mut quote_before_page_break = line("Поддержав рост", 12.0);
        quote_before_page_break.y = 100.0;
        let mut quote_after_page_break = line(
            "до 5600 долларов за унцию к концу 2028 года (рис. 1).",
            12.0,
        );
        quote_after_page_break.left = 70.0;
        quote_after_page_break.y = 400.0;
        let mut body_after = line("Выводы — самостоятельно.", 12.0);
        body_after.y = 300.0;
        let html = lines_to_html(&[
            vec![quote_before_page_break],
            vec![quote_after_page_break, body_after],
        ]);

        assert!(
            html.contains(
                "<blockquote><p>Поддержав рост до 5600 долларов за унцию к концу 2028 года (рис. 1).</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.contains("</blockquote>\n<p>Выводы — самостоятельно.</p>"));
    }

    #[test]
    fn positions_images_without_bounds_after_their_page_text() {
        let pages = vec![vec![line("Page text", 12.0)]];
        let html = lines_and_images_to_html(
            &pages,
            &[vec![PositionedImage {
                y: None,
                html: "<img src=\"data:image/jpeg;base64,unpositioned\" alt=\"\">".into(),

                quote_member: false,
            }]],
        );
        assert!(
            html.find("Page text").unwrap() < html.find("unpositioned").unwrap(),
            "{html}"
        );
    }

    #[test]
    fn optimizes_pdf_images_to_jpeg_at_or_below_the_width_limit() {
        let image = PdfImage::new(
            1201,
            2,
            ColorSpace::DeviceRGB,
            8,
            ImageData::Raw {
                pixels: vec![180; 1201 * 2 * 3],
                format: PixelFormat::RGB,
            },
        );
        let (uri, width, height) = optimize_pdf_image(&image)
            .expect("image processing should succeed")
            .expect("ordinary article image should be retained");
        assert!(uri.starts_with("data:image/jpeg;base64,"));
        assert_eq!((width, height), (1200, 2));
        let encoded = uri.strip_prefix("data:image/jpeg;base64,").unwrap();
        let bytes = STANDARD.decode(encoded).expect("data URI should be base64");
        let decoded = image::load_from_memory(&bytes).expect("compressed image should decode");
        assert_eq!((decoded.width(), decoded.height()), (1200, 2));
        assert!(!bytes.windows(2).any(|marker| marker == [0xff, 0xe1]));
    }

    #[test]
    fn recognizes_skladchik_promotional_banner_without_filtering_other_images() {
        let logo = representative_skladchik_banner([0, 0, 0]);
        let light_logo = representative_skladchik_banner([255, 255, 255]);
        assert!(is_skladchik_banner(&logo));
        assert!(
            is_skladchik_banner(&light_logo),
            "the banner should still be recognized when its background is light or masked"
        );

        let chart = image::DynamicImage::ImageRgb8(image::RgbImage::from_pixel(
            645,
            57,
            image::Rgb([30, 80, 190]),
        ));
        assert!(!is_skladchik_banner(&chart));

        let logo_pixels = logo.to_rgb8().into_raw();
        let logo_image = PdfImage::new(
            645,
            57,
            ColorSpace::DeviceRGB,
            8,
            ImageData::Raw {
                pixels: logo_pixels,
                format: PixelFormat::RGB,
            },
        );
        let optimized_logo = optimize_pdf_image(&logo_image).expect("logo should decode");
        assert!(
            optimized_logo.is_none(),
            "the banner should be omitted before it becomes inline HTML"
        );

        let light_logo_image = PdfImage::new(
            645,
            57,
            ColorSpace::DeviceRGB,
            8,
            ImageData::Raw {
                pixels: light_logo.to_rgb8().into_raw(),
                format: PixelFormat::RGB,
            },
        );
        let optimized_light_logo =
            optimize_pdf_image(&light_logo_image).expect("light logo should decode");
        assert!(
            optimized_light_logo.is_none(),
            "the light-background banner should be omitted before it becomes inline HTML"
        );
        let images = optimized_light_logo
            .map(|(uri, width, height)| PositionedImage {
                y: Some(50.0),
                html: inline_jpeg_image_html(&uri, width, height).unwrap(),

                quote_member: false,
            })
            .into_iter()
            .collect::<Vec<_>>();
        let extracted = finalize_pages_with_images(
            vec![vec![
                line("сообщение о", 12.0),
                line("том, что ему стало хуже.", 12.0),
            ]],
            vec![images],
            1,
        )
        .expect("the text around the banner should remain extractable");
        assert!(
            extracted
                .full_text
                .contains("сообщение о том, что ему стало хуже.")
        );
        assert!(!extracted.html.contains("<img "));

        let chart_image = PdfImage::new(
            645,
            57,
            ColorSpace::DeviceRGB,
            8,
            ImageData::Raw {
                pixels: chart.to_rgb8().into_raw(),
                format: PixelFormat::RGB,
            },
        );
        assert!(
            optimize_pdf_image(&chart_image)
                .expect("chart should process")
                .is_some(),
            "unrelated article images remain eligible for publication"
        );
    }

    fn representative_skladchik_banner(background: [u8; 3]) -> image::DynamicImage {
        let mut image = image::RgbImage::from_pixel(645, 57, image::Rgb(background));
        let colors = [
            [230, 35, 40],
            [245, 120, 10],
            [240, 220, 20],
            [25, 170, 65],
            [20, 170, 210],
            [30, 70, 200],
            [170, 40, 180],
        ];
        for y in 0..57i32 {
            for x in 0..57i32 {
                let dx = x - 28;
                let dy = y - 28;
                if dx * dx + dy * dy <= 26 * 26 {
                    let angle = (dy as f32).atan2(dx as f32);
                    let sector = (((angle + std::f32::consts::PI) / (2.0 * std::f32::consts::PI)
                        * colors.len() as f32) as usize)
                        .min(colors.len() - 1);
                    image.put_pixel(x as u32, y as u32, image::Rgb(colors[sector]));
                }
            }
        }
        for (x, y, width, height) in [
            (80, 3, 54, 51),
            (142, 3, 43, 51),
            (196, 3, 55, 51),
            (264, 3, 54, 51),
            (327, 3, 53, 51),
            (390, 3, 57, 51),
            (458, 3, 48, 51),
            (516, 3, 55, 51),
            (580, 3, 60, 51),
        ] {
            for py in y..y + height {
                for px in x..x + width {
                    if (px + py) % 4 != 0 {
                        image.put_pixel(px, py, image::Rgb([255, 145, 0]));
                    }
                }
            }
        }
        image::DynamicImage::ImageRgb8(image)
    }

    #[test]
    fn inline_image_policy_preserves_only_fixed_jpeg_data_uri_markup() {
        let data_uri = format!("data:image/jpeg;base64,{}", STANDARD.encode([1, 2, 3]));
        let markup = inline_jpeg_image_html(&data_uri, 3, 2).unwrap();
        assert!(is_safe_inline_jpeg_image_markup(&markup));
        assert!(inline_jpeg_image_html("https://example.test/image.jpg", 3, 2).is_none());
        assert!(inline_jpeg_image_html("data:image/png;base64,AQID", 3, 2).is_none());
        assert!(
            inline_jpeg_image_html("data:image/jpeg;base64,AQID\" onerror=\"alert(1)", 3, 2)
                .is_none()
        );
        assert!(inline_jpeg_image_html(&data_uri, 1201, 2).is_none());
    }

    #[test]
    fn markdown_preserves_safe_inline_images_in_article_order() {
        let data_uri = format!("data:image/jpeg;base64,{}", STANDARD.encode([1, 2, 3]));
        let image = inline_jpeg_image_html(&data_uri, 3, 2).unwrap();
        let markdown = html_to_markdown(&format!("<p>Before</p>\n{image}\n<p>After</p>"));
        assert!(markdown.find("Before").unwrap() < markdown.find(&image).unwrap());
        assert!(markdown.find(&image).unwrap() < markdown.find("After").unwrap());

        let unsafe_markdown = html_to_markdown(
            "<p>Before</p>\n<img src=\"https://example.test/image.jpg\">\n<p>After</p>",
        );
        assert!(unsafe_markdown.contains("\\<img src=\"https://"));
        assert!(unsafe_markdown.contains("Before") && unsafe_markdown.contains("After"));
    }

    #[test]
    fn rejects_oversized_pdf_images_before_decoding_pixel_data() {
        let image = PdfImage::new(
            super::MAX_PDF_IMAGE_DIMENSION + 1,
            1,
            ColorSpace::DeviceRGB,
            8,
            ImageData::Raw {
                pixels: Vec::new(),
                format: PixelFormat::RGB,
            },
        );
        assert!(optimize_pdf_image(&image).is_err());
    }

    #[test]
    fn promotion_match_ignores_case_quotes_and_line_wraps() {
        assert!(is_skladchik_promotion(AD));
    }

    #[test]
    fn promotion_match_requires_all_distinctive_signals() {
        assert!(!is_skladchik_promotion(
            "skladchik.ORG and Ты еще не в Клубе?"
        ));
    }

    #[test]
    fn purchase_ad_requires_leading_purchase_phrase_and_skladchik_domain() {
        assert!(is_skladchik_purchase_promotion(
            "КУПЛЕНО НА\n\nskladchik.ORG"
        ));
        assert!(!is_skladchik_purchase_promotion(
            "Article text mentions skladchik.ORG but not the purchase banner"
        ));
        assert!(!is_skladchik_purchase_promotion(
            "КУПЛЕНО НА another.example"
        ));
    }

    #[test]
    fn removes_skladchik_boundary_ad_pages_and_preserves_article_content() {
        let article = vec![
            line("Article title", 24.0),
            line("Article body remains.", 12.0),
        ];
        let purchase_ad = vec![line("КУПЛЕНО НА", 12.0), line("skladchik.ORG", 12.0)];
        let club_ad = AD.lines().map(|text| line(text, 12.0)).collect();

        let first_page_ad = finalize_pages(vec![purchase_ad, article.clone()], 2)
            .expect("article with a leading purchase ad should be extracted");
        assert!(first_page_ad.full_text.contains("Article title"));
        assert!(first_page_ad.full_text.contains("Article body remains."));
        assert!(!first_page_ad.full_text.contains("КУПЛЕНО НА"));
        assert!(!first_page_ad.html.contains("skladchik.ORG"));

        let final_page_ad = finalize_pages(vec![article, club_ad], 2)
            .expect("article with a trailing Club ad should be extracted");
        assert!(final_page_ad.full_text.contains("Article title"));
        assert!(final_page_ad.full_text.contains("Article body remains."));
        assert!(!final_page_ad.full_text.contains("Ты еще"));
        assert!(!final_page_ad.html.contains("Клуб «Складчик»"));
    }

    #[test]
    fn removes_trailing_series_navigation_after_the_complete_disclaimer() {
        for (series, teaser) in [
            (
                "Кофе с банкиром",
                "[Новостной деск] Апдейты по бумагам Русского списка",
            ),
            (
                "Пропуск на новостной деск",
                "[Заметки] Испарение капитализации Google",
            ),
        ] {
            let pages = vec![
                vec![
                    line("Article closing paragraph remains.", 12.0),
                    line(
                        "Данная информация не является инвестиционной рекомендацией.",
                        12.0,
                    ),
                    line(
                        "Данный документ не является инвестиционной рекомендацией",
                        12.0,
                    ),
                    line("Данный документ не является личной", 12.0),
                    line("инвестиционной рекомендацией", 12.0),
                ],
                vec![line(series, 20.0), line(teaser, 14.0)],
                vec![
                    line("Продолжение карточки", 14.0),
                    line("05 нояб 15:53", 10.0),
                ],
            ];

            let extracted = finalize_pages(pages, 3).expect("article text should remain");
            assert!(
                extracted
                    .full_text
                    .contains("Article closing paragraph remains.")
            );
            assert!(
                extracted
                    .full_text
                    .contains("Данная информация не является")
            );
            assert!(
                extracted
                    .full_text
                    .contains("Данный документ не является инвестиционной рекомендацией")
            );
            assert!(
                extracted
                    .full_text
                    .contains("Данный документ не является личной инвестиционной рекомендацией")
            );
            assert!(!extracted.full_text.contains(series));
            assert!(!extracted.full_text.contains(teaser));
            assert!(!extracted.full_text.contains("Продолжение карточки"));
            assert!(!extracted.full_text.contains("05 нояб 15:53"));
            assert!(
                extracted
                    .html
                    .contains("Article closing paragraph remains.")
            );
            assert!(extracted.html.contains("Данная информация не является"));
            assert!(
                extracted
                    .html
                    .contains("Данный документ не является личной инвестиционной рекомендацией")
            );
            assert!(!extracted.html.contains(series));
            assert!(!extracted.html.contains(teaser));
            assert!(!extracted.html.contains("Продолжение карточки"));
            assert!(!extracted.html.contains("05 нояб 15:53"));
        }
    }

    #[test]
    fn preserves_trailing_text_when_the_disclaimer_end_marker_is_absent() {
        let extracted = finalize_pages(
            vec![vec![
                line("Article body remains.", 12.0),
                line("Related article navigation", 12.0),
            ]],
            1,
        )
        .expect("article text should remain");

        assert!(extracted.full_text.contains("Article body remains."));
        assert!(extracted.full_text.contains("Related article navigation"));
    }

    #[test]
    fn truncates_newsdesk_navigation_at_article_end_in_both_supplied_layouts() {
        let marker = line("Пропуск на новостной деск", 20.0);
        let teasers = line(
            "[Кофе с банкиром] Article one [Новостной деск] Article two",
            14.0,
        );
        let layouts = [
            vec![
                vec![line("Article body and ending remain.", 12.0)],
                vec![marker.clone(), teasers.clone(), line("21 февр 12:00", 10.0)],
                vec![line("Куплено на сайте", 12.0), line("skladchik.ORG", 12.0)],
            ],
            vec![
                vec![line("Article body and ending remain.", 12.0)],
                vec![
                    marker,
                    teasers,
                    line("Куплено на сайте", 12.0),
                    line("skladchik.ORG", 12.0),
                    line("Все самые свежие курсы по лучшей цене!", 12.0),
                    line("21 февр 12:00", 10.0),
                ],
            ],
        ];

        for pages in layouts {
            let extracted = finalize_pages(pages, 3).expect("article text should remain");
            for content in [&extracted.full_text, &extracted.html, &extracted.markdown] {
                assert!(
                    content.contains("Article body and ending remain."),
                    "{content}"
                );
                assert!(!content.contains("Пропуск на новостной деск"), "{content}");
                assert!(!content.contains("Article one"), "{content}");
                assert!(!content.contains("Article two"), "{content}");
                assert!(!content.contains("Куплено на сайте"), "{content}");
                assert!(!content.contains("skladchik.ORG"), "{content}");
                assert!(!content.contains("Все самые свежие курсы"), "{content}");
            }
        }
    }

    #[test]
    fn preserves_newsdesk_marker_when_article_prose_continues_after_it() {
        let extracted = finalize_pages(
            vec![
                vec![line("Earlier article content.", 12.0)],
                vec![
                    line("Пропуск на новостной деск", 20.0),
                    line("[Кофе с банкиром] Teaser [Новостной деск] Teaser", 14.0),
                    line("The article continues with substantive prose.", 12.0),
                    line("21 февр 12:00", 10.0),
                ],
            ],
            2,
        )
        .expect("article text should remain");

        assert!(extracted.full_text.contains("Пропуск на новостной деск"));
        assert!(extracted.full_text.contains("Teaser"));
        assert!(
            extracted
                .full_text
                .contains("The article continues with substantive prose.")
        );
        assert!(
            extracted
                .html
                .contains("The article continues with substantive prose.")
        );
    }

    #[test]
    fn newsdesk_cutoff_keeps_only_images_before_the_marker_across_outputs() {
        let mut article_end = line("Article ending remains.", 12.0);
        article_end.y = 130.0;
        let mut marker = line("Пропуск на новостной деск", 20.0);
        marker.y = 100.0;
        let mut teasers = line(
            "[Кофе с банкиром] Article one [Новостной деск] Article two",
            14.0,
        );
        teasers.y = 80.0;
        let mut teaser_date = line("21 февр 12:00", 10.0);
        teaser_date.y = 70.0;
        let images = vec![
            vec![PositionedImage {
                y: Some(100.0),
                html: "<img src=\"data:image/jpeg;base64,QUJD\" alt=\"\" width=\"1\" height=\"1\">".into(),


                quote_member: false,}],
            vec![
                PositionedImage {
                    y: Some(110.0),
                    html: "<img src=\"data:image/jpeg;base64,REVGRw==\" alt=\"\" width=\"1\" height=\"1\">".into(),

                    quote_member: false,},
                PositionedImage {
                    y: Some(90.0),
                    html: "<img src=\"data:image/jpeg;base64,SElKSg==\" alt=\"\" width=\"1\" height=\"1\">".into(),

                    quote_member: false,},
            ],
            vec![PositionedImage {
                y: Some(90.0),
                html: "<img src=\"data:image/jpeg;base64,TEVUVVI=\" alt=\"\" width=\"1\" height=\"1\">".into(),


                quote_member: false,}],
        ];
        let pages = vec![
            vec![article_end],
            vec![marker, teasers, teaser_date],
            vec![line("02 мар 00:47", 10.0)],
        ];

        let extracted =
            finalize_pages_with_images(pages, images, 3).expect("article text should remain");

        for content in [&extracted.html, &extracted.markdown] {
            assert!(content.contains("QUJD"), "{content}");
            assert!(content.contains("REVGRw=="), "{content}");
            assert!(!content.contains("SElKSg=="), "{content}");
            assert!(!content.contains("TEVUVVI="), "{content}");
            assert!(!content.contains("Пропуск на новостной деск"), "{content}");
            assert!(!content.contains("02 мар 00:47"), "{content}");
        }
        assert!(extracted.full_text.contains("Article ending remains."));
        assert!(!extracted.full_text.contains("02 мар 00:47"));
    }

    #[test]
    fn strips_sponsr_chrome_before_identifiable_article_title() {
        let mut page = vec![
            line("sponsr", 24.0),
            line("CrimsonAlter – Analytics", 12.0),
            line("27 февр 11:44", 10.0),
            line("58 минут", 10.0),
            line("[Философское] «Старые деньги» — FAQ:", 22.0),
            line("как правильно считать дивиденды", 22.0),
            line("Body paragraph starts here.", 12.0),
        ];
        strip_sponsr_preamble(&mut page);
        assert_eq!(page[0].text(), "[Философское] «Старые деньги» — FAQ:");
        assert_eq!(page.len(), 3);
    }

    #[test]
    fn removes_crimsonanalytics_header_before_the_article_title() {
        let pages = vec![vec![
            line("Кримсон Аналитика –", 22.0),
            line("CrimsonAnalytics", 22.0),
            line("Кримсон Аналитика – CrimsonAnalytics", 12.0),
            line("19 нояб 10:49", 10.0),
            line("1 минута", 10.0),
            line(
                "[Новостной деск] Последствия ударов по Крымскому мосту",
                22.0,
            ),
            line("Сразу к делу, дорогие коллеги.", 12.0),
        ]];

        let extracted = finalize_pages(pages, 1).expect("article text should remain");
        assert!(
            extracted
                .first_page
                .starts_with("[Новостной деск] Последствия ударов"),
            "{}",
            extracted.first_page
        );
        assert!(!extracted.first_page.contains("Кримсон Аналитика"));
        assert!(!extracted.first_page.contains("19 нояб 10:49"));
        assert!(!extracted.first_page.contains("1 минута"));
    }

    #[test]
    fn renders_long_wrapped_crimsonanalytics_headline_as_one_title() {
        let mut body_line = line("Тело статьи начинается здесь.", 12.0);
        body_line.gap_before = 30.0;
        let pages = vec![vec![
            line("Кримсон Аналитика – CrimsonAnalytics", 22.0),
            line("19 нояб 10:49", 10.0),
            line("1 минута", 10.0),
            line("[Новостной деск] Последствия ударов", 22.5),
            line("по Крымскому мосту, контуры «плана", 22.5),
            line("Кушнера» по продаже «украинского", 22.5),
            line("будущего» лондонским покровителям", 22.5),
            line("Зеленского и пять причин в пользу", 22.5),
            line("возобновления «горячей» войны с Ираном", 22.5),
            line("Сразу к делу, дорогие коллеги.", 12.0),
            body_line,
        ]];

        let mut extracted = finalize_pages(pages, 1).expect("article text should remain");
        super::repair_sponsr_title_from_filename(
            "[Новостнои\u{0306} деск] Последствия ударов по Крымскому мосту, контуры «плана Кушнера» по продаже «украинского будущего» лондонским покровителям Зеленского и пять причин в пользу возобновления «горячей» войны с Ираном [skladchik.org].pdf",
            &mut extracted,
        );
        let title = "[Новостной деск] Последствия ударов по Крымскому мосту, контуры «плана Кушнера» по продаже «украинского будущего» лондонским покровителям Зеленского и пять причин в пользу возобновления «горячей» войны с Ираном";
        assert!(
            extracted
                .html
                .starts_with(&format!("<h2><strong>{title}</strong></h2>")),
            "{}",
            extracted.html
        );
        assert_eq!(
            extracted.html.matches(title).count(),
            1,
            "{}",
            extracted.html
        );
        assert!(
            extracted
                .html
                .contains("<p>Сразу к делу, дорогие коллеги.</p>"),
            "{}",
            extracted.html
        );
        assert!(
            extracted
                .html
                .ends_with("<p>Тело статьи начинается здесь.</p>"),
            "{}",
            extracted.html
        );
        assert!(!extracted.html.contains("19 нояб 10:49"));
        assert!(!extracted.html.contains("1 минута"));
    }

    #[test]
    fn keeps_content_when_sponsr_title_is_ambiguous() {
        let mut page = vec![line("sponsr", 24.0), line("Short text", 12.0)];
        strip_sponsr_preamble(&mut page);
        assert_eq!(page.len(), 2);
    }

    #[test]
    fn strips_sponsr_branding_from_all_pages_but_preserves_article_mentions() {
        let mut pages = vec![
            vec![
                line("Article before branding.", 12.0),
                StyledLine {
                    runs: ["Кримсон", " Аналитика — ", "CrimsonAnalytics"]
                        .into_iter()
                        .map(|text| StyledRun {
                            text: text.into(),
                            bold: false,
                            italic: false,
                        })
                        .collect(),
                    size: 9.0,
                    gap_before: 0.0,
                    left: 50.0,
                    y: 0.0,

                    quote_member: false,
                },
                line("Article after branding.", 12.0),
                line("CrimsonAlter – Analytics", 9.0),
            ],
            vec![
                line(
                    "The article discusses Кримсон Аналитика – CrimsonAnalytics in context.",
                    12.0,
                ),
                line("Кримсон Аналитика – CrimsonAnalytics", 9.0),
            ],
        ];

        strip_sponsr_branding(&mut pages);

        let text = pages
            .iter()
            .flatten()
            .map(StyledLine::text)
            .collect::<Vec<_>>()
            .join("\n");
        let html = lines_to_html(&pages);
        assert!(text.contains("Article before branding."));
        assert!(text.contains("Article after branding."));
        assert!(
            text.contains("The article discusses Кримсон Аналитика – CrimsonAnalytics in context.")
        );
        assert!(text.contains("CrimsonAlter – Analytics"));
        assert_eq!(text.matches("Кримсон Аналитика").count(), 1);
        assert_eq!(html.matches("Кримсон Аналитика").count(), 1);
        assert!(!html.contains("Кримсон Аналитика — CrimsonAnalytics</p>"));
    }

    #[test]
    fn strips_branding_from_the_supplied_pdf_opening_sequence() {
        let mut pages = vec![vec![
            line(
                "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225",
                10.0,
            ),
            line("Кримсон Аналитика – CrimsonAnalytics", 9.0),
            line("Традиционно напоминаю несколько моментов:", 12.0),
        ]];

        strip_sponsr_branding(&mut pages);

        let html = lines_to_html(&pages);
        assert_eq!(
            html,
            "<p>Предыдущий апдейт тут -&gt; sponsr.ru/crimsonanalytics/172225</p>\n<h2>Традиционно напоминаю несколько моментов:</h2>"
        );
        assert!(!html.contains("Кримсон Аналитика"));
    }

    fn line(text: &str, size: f32) -> StyledLine {
        StyledLine {
            runs: vec![StyledRun {
                text: text.into(),
                bold: false,
                italic: false,
            }],
            size,
            gap_before: 0.0,
            left: 50.0,
            y: 0.0,

            quote_member: false,
        }
    }

    fn supplied_pdf_body_line(text: &str) -> StyledLine {
        let mut line = line(text, 12.0);
        line.left = 60.0;
        line
    }

    #[test]
    fn large_gap_continuation_requires_continuation_punctuation() {
        let previous = line(
            "Нужно всей планетой платить очень много денег зелёным спасителям,",
            15.0,
        );
        let next = line(
            "а доказательством их эффективности будет то, что напророченная",
            15.0,
        );
        assert!(large_gap_continues_sentence(&previous, &next));

        let completed = line("Первый абзац закончен.", 15.0);
        assert!(!large_gap_continues_sentence(&completed, &next));
    }

    #[test]
    fn large_gap_continuation_recognizes_honorific_before_uppercase_text() {
        for (previous, next) in [
            (
                "Понедельник, ув. друзья, и в кабине «Орбитального экспресса» ув.",
                "Александр Романов с захватывающим вопросом о вопросах.",
            ),
            (
                "В первую очередь стоит отметить ценность стартового тезиса ув.",
                "Собеседника. Идея «геноцида неизвестности» соответствует.",
            ),
        ] {
            assert!(large_gap_continues_sentence(
                &line(previous, 15.0),
                &line(next, 15.0)
            ));
        }

        assert!(!large_gap_continues_sentence(
            &line("Первый абзац полностью завершен.", 15.0),
            &line("Следующий абзац начинается здесь.", 15.0),
        ));
        assert!(!large_gap_continues_sentence(
            &line("Составное слово содержитнеув.", 15.0),
            &line("Продолжение начинается здесь.", 15.0),
        ));
    }

    #[test]
    fn large_gap_continuation_rejects_incompatible_alignment_and_style() {
        let previous = line("A sentence continues,", 15.0);
        let mut next = line("with matching layout.", 15.0);

        next.left = 60.0;
        assert!(!large_gap_continues_sentence(&previous, &next));

        next.left = previous.left;
        next.runs[0].bold = true;
        assert!(!large_gap_continues_sentence(&previous, &next));
    }

    #[test]
    fn strips_matching_page_number_wherever_it_appears_in_extracted_order() {
        let mut leading = vec![line("  2  ", 10.0), line("Article starts here", 12.0)];
        strip_page_label_lines(&mut leading, 2);
        assert_eq!(
            leading.iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Article starts here"]
        );

        let mut later = vec![line("Article", 12.0), line("2", 10.0), line("More", 12.0)];
        strip_page_label_lines(&mut later, 2);
        assert_eq!(
            later.iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Article", "More"]
        );
    }

    #[test]
    fn preserves_nonmatching_or_body_numbers() {
        let mut lines = vec![line("3", 10.0), line("Page 2", 12.0), line("2 items", 12.0)];
        strip_page_label_lines(&mut lines, 2);
        assert_eq!(
            lines.iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["3", "Page 2", "2 items"]
        );
    }

    #[test]
    fn strips_labels_by_content_position_when_leading_ad_shifts_printed_numbering() {
        let mut pages = vec![
            vec![line("1", 11.0), line("Title", 22.0)],
            vec![
                line("First content page body", 12.0),
                line("2 items", 12.0),
                line("2", 11.0),
            ],
            vec![line("3", 11.0), line("Second content page body", 12.0)],
        ];

        strip_page_labels_by_content_position(&mut pages);

        assert_eq!(
            pages[0].iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Title"]
        );
        assert_eq!(
            pages[1].iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["First content page body", "2 items"]
        );
        assert_eq!(
            pages[2].iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Second content page body"]
        );
    }

    #[test]
    fn joins_wrapped_lines_inside_a_paragraph() {
        let input = "Четверг, ув. друзья, и самое время вступить на офигенно скользкий лёд и\nпройтись под его весёлый хруст по настоящему и будущему великой\nстраны.";
        assert_eq!(
            normalize_text(input),
            "Четверг, ув. друзья, и самое время вступить на офигенно скользкий лёд и пройтись под его весёлый хруст по настоящему и будущему великой страны."
        );
    }

    #[test]
    fn preserves_paragraph_heading_and_list_boundaries() {
        let input =
            "Heading\n\nFirst paragraph wraps\nover two lines.\n\n- First item\n\n- Second item";
        assert_eq!(
            normalize_text(input),
            "Heading\n\nFirst paragraph wraps over two lines.\n\n- First item\n\n- Second item"
        );
    }

    #[test]
    fn safe_html_uses_reflowed_paragraphs_and_keeps_escaping() {
        let normalized =
            normalize_text("First <span> wraps\nline & continues.\n\nSecond paragraph.");
        assert_eq!(
            text_to_safe_html(&normalized),
            "<p>First &lt;span&gt; wraps line &amp; continues.</p>\n<p>Second paragraph.</p>"
        );
    }

    #[test]
    fn rejects_xml_1_0_forbidden_control_characters() {
        assert!(!is_xml_10_char('\u{2}'));
        assert!(is_xml_10_char('\t'));
        assert!(is_xml_10_char('ё'));
        assert!(is_xml_10_char('𐀀'));
    }

    #[test]
    fn generated_text_keeps_normalization_and_safe_html_invariants() {
        let mut rng = StdRng::seed_from_u64(0x004b_5041_5045_5253);
        for _ in 0..512 {
            let mut bytes = vec![0; rng.gen_range(0..512)];
            rng.fill_bytes(&mut bytes);
            let raw = String::from_utf8_lossy(&bytes);
            let normalized = normalize_text(&raw);

            assert_eq!(normalize_text(&normalized), normalized);
            assert!(!normalized.contains('\0'));
            assert!(!normalized.contains('\u{fffd}'));

            let html = text_to_safe_html(&normalized);
            for fragment in html.split('<').skip(1) {
                let (tag, _) = fragment.split_once('>').expect("well-formed generated tag");
                assert!(matches!(tag, "p" | "/p"), "unexpected tag <{tag}>");
            }
            assert!(!html.contains("<script"));
            assert!(!html.contains("<img"));
            assert!(matches!(
                super::classify_promotion(&raw, &normalized),
                "publish" | "promotional"
            ));
        }
    }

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
        let bytes = include_bytes!("../fuzz/corpus/pdf_bytes/cmap-invalid-utf8.pdf");

        assert!(extract_pdf(bytes, 2 * 1024 * 1024).is_err());
    }

    #[test]
    fn malformed_pdf_with_utf8_object_header_does_not_panic() {
        let bytes = include_bytes!("../fuzz/corpus/pdf_bytes/utf8_obj_boundary_crash");

        let _ = extract_pdf(bytes, 2 * 1024 * 1024);
    }

    fn simple_pdf_pages(texts: &[&str]) -> Vec<u8> {
        let font_id = 3 + 2 * texts.len();
        let mut objects = vec![
            "<< /Type /Catalog /Pages 2 0 R >>".to_owned(),
            format!(
                "<< /Type /Pages /Kids [{}] /Count {} >>",
                (0..texts.len())
                    .map(|index| format!("{} 0 R", 3 + 2 * index))
                    .collect::<Vec<_>>()
                    .join(" "),
                texts.len()
            ),
        ];
        for (index, text) in texts.iter().enumerate() {
            let page_id = 3 + 2 * index;
            let content_id = page_id + 1;
            objects.push(format!(
                "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 {font_id} 0 R >> >> /Contents {content_id} 0 R >>"
            ));
            let content = format!("BT /F1 12 Tf 50 700 Td ({text}) Tj ET");
            objects.push(format!(
                "<< /Length {} >>\nstream\n{content}\nendstream",
                content.len() + 1
            ));
        }
        objects.push("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>".to_owned());
        let mut output = b"%PDF-1.4\n".to_vec();
        let mut offsets = Vec::new();
        for (index, object) in objects.iter().enumerate() {
            offsets.push(output.len());
            output.extend(format!("{} 0 obj\n{object}\nendobj\n", index + 1).as_bytes());
        }
        let xref = output.len();
        output.extend(format!("xref\n0 {}\n0000000000 65535 f \n", objects.len() + 1).as_bytes());
        for offset in offsets {
            output.extend(format!("{offset:010} 00000 n \n").as_bytes());
        }
        output.extend(
            format!(
                "trailer\n<< /Size {} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n",
                objects.len() + 1
            )
            .as_bytes(),
        );
        output
    }

    fn styled_pdf_page(lines: &[(&str, f32, f32)]) -> Vec<u8> {
        let mut stream = String::from("BT\n");
        for (text, size, y) in lines {
            let encoded = text
                .bytes()
                .map(|byte| format!("{byte:02x}"))
                .collect::<String>();
            stream.push_str(&format!("1 0 0 1 50 {y} Tm /F1 {size} Tf <{encoded}> Tj\n"));
        }
        stream.push_str("ET");
        let objects = [
            "<< /Type /Catalog /Pages 2 0 R >>".to_owned(),
            "<< /Type /Pages /Kids [3 0 R] /Count 1 >>".to_owned(),
            "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>".to_owned(),
            format!(
                "<< /Length {} >>\nstream\n{stream}\nendstream",
                stream.len() + 1
            ),
            "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>".to_owned(),
        ];
        let mut output = b"%PDF-1.4\n".to_vec();
        let mut offsets = Vec::new();
        for (index, object) in objects.iter().enumerate() {
            offsets.push(output.len());
            output.extend(format!("{} 0 obj\n{object}\nendobj\n", index + 1).as_bytes());
        }
        let xref = output.len();
        output.extend(format!("xref\n0 {}\n0000000000 65535 f \n", objects.len() + 1).as_bytes());
        for offset in offsets {
            output.extend(format!("{offset:010} 00000 n \n").as_bytes());
        }
        output.extend(
            format!(
                "trailer\n<< /Size {} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n",
                objects.len() + 1
            )
            .as_bytes(),
        );
        output
    }

    #[test]
    fn pdf_opening_title_and_lead_stay_separate_blocks_without_bold_title() {
        let extracted = super::extract_pdf(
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
    fn keeps_wrapped_crimsonanalytics_title_and_bold_literal_disclaimer() {
        let mut disclaimer = line("", 12.0);
        disclaimer.runs = vec![
            StyledRun {
                text: "**это не ".into(),
                bold: false,
                italic: false,
            },
            StyledRun {
                text: "инвестиционные".into(),
                bold: true,
                italic: false,
            },
            StyledRun {
                text: " рекомендации**".into(),
                bold: false,
                italic: false,
            },
        ];
        let pages = vec![vec![
            line("[Кофе с банкиром] Последствия поражения", 20.0),
            line("Трампа и триумфа дипстейта: ИИ-активы,", 20.0),
            line("Ормузский кризис, золото и заработки на", 20.0),
            line("деклассированных элементах и спонсорах", 20.0),
            line("Демпартии.", 20.0),
            disclaimer,
            line("Сразу к делу, коллеги!", 12.0),
        ]];

        assert_eq!(
            lines_to_html(&pages),
            "<h2>[Кофе с банкиром] Последствия поражения Трампа и триумфа дипстейта: ИИ-активы, Ормузский кризис, золото и заработки на деклассированных элементах и спонсорах Демпартии.</h2>\n<p><strong>**это не инвестиционные рекомендации**</strong></p>\n<p>Сразу к делу, коллеги!</p>"
        );
    }

    #[test]
    fn preserves_unmatched_asterisks_as_ordinary_text() {
        assert_eq!(
            lines_to_html(&[vec![line("An unmatched ** marker remains literal.", 12.0)]]),
            "<p>An unmatched ** marker remains literal.</p>"
        );
    }

    #[test]
    fn pdf_oxide_default_text_extraction_preserves_page_text_and_safe_html() {
        let extracted = super::extract_pdf(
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
    fn line_end_hyphen_reconstruction_preserves_source_text() {
        let extracted = finalize_pages(
            vec![vec![
                line("Стоит начать жить по-", 12.0),
                line("своему, как это бывает", 12.0),
            ]],
            1,
        )
        .unwrap();
        assert!(!extracted.full_text.contains("[исправлено:"));
        assert!(!extracted.html.contains("[исправлено:"));
        assert!(!extracted.markdown.contains("[исправлено:"));
    }

    #[test]
    fn pdf_without_an_extractable_text_layer_fails_without_ocr() {
        let error = super::extract_pdf(&simple_pdf_pages(&[""]), 1024 * 1024)
            .expect_err("an empty text layer must not publish an empty article");
        assert!(error.contains("no usable native text"), "{error}");
    }

    #[test]
    fn removes_sponsr_date_only_and_reading_duration_after_filename_title() {
        let filename = "[Философское] «Корпоративная скотина» — краткий учебник прикладного и финансового карьеризма _ CrimsonAlter – Analytics _ Sponsr.pdf";
        let title = "[Философское] «Корпоративная скотина» — краткий учебник прикладного и финансового карьеризма _ CrimsonAlter – Analytics _ Sponsr";
        let article = "Сразу к делу, коллеги.";
        let later_metadata_mention = "На 11 июля 2024 года анализ занял 54 минуты.";
        let mut extracted = super::ExtractedText {
            full_text: format!(
                "{title}\n\n11 июля 2024\n\n54 минуты\n\n{article}\n\n{later_metadata_mention}"
            ),
            html: format!(
                "<h2><strong>{title}</strong></h2>\n<p>11 июля 2024</p>\n<blockquote><p>54 минуты</p></blockquote>\n<p>{article}</p>\n<p>{later_metadata_mention}</p>"
            ),
            markdown: String::new(),
            first_page: format!("{title}\n11 июля 2024\n54 минуты\n{article}"),
            page_count: 1,
        };

        super::repair_sponsr_title_from_filename(filename, &mut extracted);

        assert!(
            extracted
                .html
                .starts_with(&format!("<h2><strong>{title}</strong></h2>")),
            "{}",
            extracted.html
        );
        assert!(
            !extracted.html.contains("<p>11 июля 2024</p>"),
            "{}",
            extracted.html
        );
        assert!(
            !extracted
                .html
                .contains("<blockquote><p>54 минуты</p></blockquote>"),
            "{}",
            extracted.html
        );
        assert!(extracted.html.contains(article), "{}", extracted.html);
        assert!(
            extracted.html.contains(later_metadata_mention),
            "{}",
            extracted.html
        );
        for text in [&extracted.first_page, &extracted.full_text] {
            assert!(text.starts_with(title), "{text}");
            assert!(
                !text.lines().any(|line| line.trim() == "11 июля 2024"),
                "{text}"
            );
            assert!(
                !text.lines().any(|line| line.trim() == "54 минуты"),
                "{text}"
            );
            assert!(text.contains(article), "{text}");
        }
        assert!(extracted.markdown.starts_with("## **\\[Философское\\]"));
        assert!(!extracted.markdown.contains("\n\n11 июля 2024\n\n"));
        assert!(!extracted.markdown.contains("> 54 минуты"));
        assert!(extracted.markdown.contains(later_metadata_mention));
    }

    #[test]
    fn restores_sponsr_heading_and_removes_publication_metadata_from_document_name() {
        let mut extracted = super::ExtractedText {
            full_text: "27 февр 11:44 58 минут Сразу к делу, коллеги.".into(),
            html: "<h1>27 февр 11:44 58 минут</h1>\n<h2>Сразу к делу, коллеги.</h2>".into(),
            markdown: String::new(),
            first_page: "27 февр 11:44 58 минут Сразу к делу, коллеги.".into(),
            page_count: 1,
        };
        super::repair_sponsr_title_from_filename(
            "[Философское] «Старые деньги» — FAQ_ как правильно считать дивиденды [sklad.pdf",
            &mut extracted,
        );
        assert_eq!(
            extracted.html,
            "<h2><strong>[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды</strong></h2>\n<p>Сразу к делу, коллеги.</p>"
        );
        assert_eq!(
            extracted.first_page,
            "[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды\nСразу к делу, коллеги."
        );
        assert_eq!(
            extracted.full_text,
            "[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды\n\nСразу к делу, коллеги."
        );
        assert_eq!(
            extracted.markdown,
            "## **\\[Философское\\] «Старые деньги» — FAQ: как правильно считать дивиденды**\n\nСразу к делу, коллеги."
        );
    }

    #[test]
    fn promotes_full_headline_after_duplicate_filename_preview() {
        let cases = [
            (
                "2026.11.05 192688 [Новостной деск] Апдейты по бумагам «Русского списка» [skladchik.org].pdf",
                "[Новостной деск] Апдейты по бумагам «Русского списка»",
                "[Новостной деск] Апдейты по бумагам «Русского списка»: акции, коммерческая недвига, золото… Плюс: последствия выборов в США, отставка Лагард, уход главного защитника российских ЗВР, а также «ГУЛАГ-202» и прочие интересности с неприятностями",
                "",
            ),
            (
                "2026.11.11 193834 [Кофе с банкиром] Последствия поражения Трампа [skladchik.org].pdf",
                "[Кофе с банкиром] Последствия поражения Трампа",
                "[Кофе с банкиром] Последствия поражения Трампа и триумфа дипстейта: ИИ-активы, Ормузский кризис, золото и заработки на деклассированных элементах и спонсорах Демпартии.",
                "<p>11 нояб 0:33</p>\n<blockquote><p>1 минута</p></blockquote>\n",
            ),
            (
                "2026.11.19 195811 [Новостной деск] Последствия ударов по Крымскому мосту [skladchik.org].pdf",
                "[Новостной деск] Последствия ударов по Крымскому мосту",
                "[Новостной деск] Последствия ударов по Крымскому мосту, контуры «плана Кушнера» по продаже «украинского будущего» лондонским покровителям Зеленского и пять причин в пользу возобновления «горячей» войны с Ираном",
                "",
            ),
            (
                "2026.11.30 197935 [Новостной деск] Новый импичмент Трампу [skladchik.org].pdf",
                "[Новостной деск] Новый импичмент Трампу",
                "[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты",
                "",
            ),
        ];

        for (filename, preview, title, metadata) in cases {
            let disclaimer = "<p><strong>**это не инвестиционные рекомендации**</strong></p>";
            let mut extracted = super::ExtractedText {
                full_text: format!(
                    "{preview}\n\n{metadata}{title}\n\nэто не инвестиционные рекомендации\n\nСразу к делу, коллеги."
                ),
                html: format!(
                    "<h2><strong>{preview}</strong></h2>\n{metadata}<p>{title}</p>\n{disclaimer}\n<p>Сразу к делу, коллеги.</p>"
                ),
                markdown: String::new(),
                first_page: format!(
                    "{preview}\n{metadata}{title}\nэто не инвестиционные рекомендации"
                ),
                page_count: 1,
            };

            super::repair_sponsr_title_from_filename(filename, &mut extracted);

            assert!(
                extracted.html.starts_with(&format!("<h2>{title}</h2>")),
                "{}",
                extracted.html
            );
            assert_eq!(
                extracted.html.matches(title).count(),
                1,
                "{}",
                extracted.html
            );
            assert!(
                !extracted.html.contains("11 нояб 0:33"),
                "{}",
                extracted.html
            );
            assert!(!extracted.html.contains("1 минута"), "{}", extracted.html);
            assert!(extracted.html.contains(disclaimer), "{}", extracted.html);
            assert!(
                extracted.markdown.starts_with("## "),
                "{}",
                extracted.markdown
            );
            assert!(
                extracted.full_text.starts_with(title),
                "{}",
                extracted.full_text
            );
            assert_eq!(
                extracted.full_text.matches(title).count(),
                1,
                "{}",
                extracted.full_text
            );
            assert_eq!(
                extracted.full_text.matches(preview).count(),
                1,
                "{}",
                extracted.full_text
            );
            assert!(
                !extracted.full_text.contains("11 нояб 0:33"),
                "{}",
                extracted.full_text
            );
            assert!(
                !extracted.full_text.contains("1 минута"),
                "{}",
                extracted.full_text
            );
            assert!(
                extracted.first_page.starts_with(title),
                "{}",
                extracted.first_page
            );
            assert_eq!(
                extracted.first_page.matches(title).count(),
                1,
                "{}",
                extracted.first_page
            );
            assert_eq!(
                extracted.first_page.matches(preview).count(),
                1,
                "{}",
                extracted.first_page
            );
            assert!(
                !extracted.first_page.contains("11 нояб 0:33"),
                "{}",
                extracted.first_page
            );
            assert!(
                !extracted.first_page.contains("1 минута"),
                "{}",
                extracted.first_page
            );
        }
    }

    #[test]
    fn does_not_promote_a_candidate_that_does_not_extend_filename_preview() {
        let preview = "[Новостной деск] Новый импичмент Трампу";
        let unrelated = "Подробности политической ситуации в Вашингтоне";
        let filename =
            "2026.11.30 197935 [Новостной деск] Новый импичмент Трампу [skladchik.org].pdf";
        let mut extracted = super::ExtractedText {
            full_text: format!("{preview}\n\n{unrelated}\n\nТекст статьи."),
            html: format!(
                "<h2><strong>{preview}</strong></h2>\n<p>{unrelated}</p>\n<p>Текст статьи.</p>"
            ),
            markdown: String::new(),
            first_page: format!("{preview}\n{unrelated}"),
            page_count: 1,
        };

        super::repair_sponsr_title_from_filename(filename, &mut extracted);

        assert!(
            extracted
                .html
                .starts_with(&format!("<h2><strong>{preview}</strong></h2>")),
            "{}",
            extracted.html
        );
        assert!(
            extracted.html.contains(&format!("<p>{unrelated}</p>")),
            "{}",
            extracted.html
        );
        assert!(
            extracted.full_text.contains(unrelated),
            "{}",
            extracted.full_text
        );
        assert!(
            extracted.first_page.contains(unrelated),
            "{}",
            extracted.first_page
        );
    }

    #[test]
    fn filename_recovered_sponsr_title_keeps_body_blocks_and_clear_section_heading() {
        let mut extracted = super::ExtractedText {
            full_text: "27 февр 11:44 58 минут body".into(),
            html: "<p>27 февр 11:44</p>\n<h1><strong>это не инвестиционные рекомендации</strong></h1>\n<h2>Сразу к делу, коллеги.</h2>\n<h2><strong>Раздел статьи</strong></h2>\n<blockquote><p>Традиционные технические предуведомления:</p></blockquote>\n<p>Обычный текст после цитаты.</p>".into(),
            markdown: String::new(),
            first_page: "27 февр 11:44 58 минут body".into(),
            page_count: 1,
        };
        super::repair_sponsr_title_from_filename(
            "[Философское] «Старые деньги» — FAQ_ как правильно считать дивиденды.pdf",
            &mut extracted,
        );
        assert!(extracted.html.starts_with("<h2><strong>[Философское] «Старые деньги» — FAQ: как правильно считать дивиденды</strong></h2>"));
        assert!(
            extracted
                .html
                .contains("<p><strong>это не инвестиционные рекомендации</strong></p>")
        );
        assert!(extracted.html.contains("<p>Сразу к делу, коллеги.</p>"));
        assert!(extracted.markdown.starts_with("## **\\[Философское\\]"));
        assert!(
            extracted
                .markdown
                .contains("> Традиционные технические предуведомления:")
        );
        assert!(
            extracted
                .html
                .contains("<h2><strong>Раздел статьи</strong></h2>")
        );
        assert!(
            extracted.html.contains(
                "<blockquote><p>Традиционные технические предуведомления:</p></blockquote>"
            )
        );
        assert!(
            extracted
                .html
                .ends_with("<p>Обычный текст после цитаты.</p>")
        );
        assert!(!extracted.html.contains("27 февр 11:44"));
    }

    #[test]
    fn markdown_renderer_preserves_semantic_blocks_and_escapes_source_markup() {
        assert_eq!(
            super::html_to_markdown(
                "<h1>Title &amp; intro</h1>\n<h2><strong>Section</strong></h2>\n<p><em>Soft</em> and **literal** &lt;script&gt;</p>\n<blockquote><p>Notice one</p>\n<p><strong>Notice two</strong></p></blockquote>"
            ),
            "## Title & intro\n\n## **Section**\n\n_Soft_ and \\*\\*literal\\*\\* \\<script\\>\n\n> Notice one\n>\n> **Notice two**"
        );
    }

    #[test]
    fn markdown_renderer_converts_bold_heading_paragraphs() {
        assert_eq!(
            super::html_to_markdown("<h2>Title</h2>\n<p><b>Deeper section</b></p>"),
            "## Title\n\n**Deeper section**"
        );
    }

    #[test]
    fn cache_fingerprint_contains_pdf_oxide_and_processing_revision() {
        let source = "source-md5";
        let processed = cache_fingerprint(source);
        assert_eq!(processed, format!("pdf-text-v54:pdf_oxide:{source}"));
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

    #[test]
    fn normalizes_article_headings_to_one_title_and_a_valid_hierarchy() {
        let html =
            "<p>Lead</p>\n<h1>Article title</h1>\n<h1>Section title</h1>\n<h3>Nested section</h3>";
        let normalized = normalize_article_heading_html(html, "filename.pdf");
        assert_eq!(
            normalized,
            "<h2>Article title</h2>\n<p>Lead</p>\n\n<h3>Section title</h3>\n<p><b>Nested section</b></p>"
        );
        assert_eq!(normalized.matches("<h1>").count(), 0);
        assert_eq!(normalized.matches("<h4>").count(), 0);
    }

    #[test]
    fn filename_display_title_keeps_date_and_removes_provider_suffix() {
        assert_eq!(
            filename_display_title("nested/2026-12-04 [skladchik.org].pdf"),
            "2026-12-04"
        );
        assert_eq!(
            filename_display_title("2026-12-04 [skladchik.org].PDF"),
            "2026-12-04"
        );
        assert_eq!(filename_display_title("article.pdf"), "article");

        for filename in [
            "2026-11-05 [skladchik.org].pdf",
            "2026-12-04 [skladchik.org].pdf",
        ] {
            let html = normalize_article_heading_html("<p>Article body</p>", filename);
            assert_eq!(html, "<p>Article body</p>");
            assert!(!html_to_markdown(&html).contains("2026-"));
            assert_eq!(filename_display_title(filename), filename[..10]);
        }

        assert_eq!(
            normalize_article_heading_html("<p>Article body</p>", "article.pdf"),
            "<h2>article</h2>\n<p>Article body</p>"
        );
        assert_eq!(
            normalize_article_heading_html(
                "<h2>Article title</h2>\n<p>Article body</p>",
                "2026-12-04 [skladchik.org].pdf"
            ),
            "<h2>Article title</h2>\n<p>Article body</p>"
        );

        let normalized = normalize_article_heading_html(
            "<h3>Поражение Трампа, приключение Зеленского</h3>\n<h4>Трамп и поражение</h4>\n<p>Article body</p>",
            "2026-11-05 [skladchik.org].pdf",
        );
        assert_eq!(
            normalized,
            "<h2>Поражение Трампа, приключение Зеленского</h2>\n<h3>Трамп и поражение</h3>\n<p>Article body</p>"
        );
        assert!(html_to_markdown(&normalized).starts_with("## Поражение Трампа"));

        let normalized = normalize_article_heading_html(
            "<h2>Article title</h2>\n<h2><strong>Трамп и поражение</strong></h2>\n<p>Article body</p>",
            "[Философское] Старые деньги [sklad.pdf",
        );
        assert_eq!(
            normalized,
            "<h2>Article title</h2>\n<h3><strong>Трамп и поражение</strong></h3>\n<p>Article body</p>"
        );
        assert!(html_to_markdown(&normalized).contains("### **Трамп и поражение**"));

        let normalized = normalize_article_heading_html(
            "<h2><strong>Article title</strong></h2>\n<p><b>Трамп и поражение</b></p>\n<p><b>This is a full bold sentence.</b></p>",
            "2026-11-05 [skladchik.org].pdf",
        );
        assert_eq!(
            normalized,
            "<h2><strong>Article title</strong></h2>\n<h3><b>Трамп и поражение</b></h3>\n<p><b>This is a full bold sentence.</b></p>"
        );
        let markdown = html_to_markdown(&normalized);
        assert!(markdown.contains("### **Трамп и поражение**"));
        assert!(!markdown.contains("### **This is a full bold sentence.**"));
    }

    #[test]
    fn uses_filename_title_when_article_has_no_h1_and_repairs_heading_skips() {
        let normalized = normalize_article_heading_html(
            "<h3>Section</h3>\n<h2>Another section</h2>",
            "reference.pdf",
        );
        assert_eq!(
            normalized,
            "<h2>reference</h2>\n<h3>Section</h3>\n<h3>Another section</h3>"
        );
        assert_eq!(normalized.matches("<h1>").count(), 0);
    }

    #[test]
    fn normalizes_current_heading_levels_and_boldifies_deeper_headings() {
        let normalized = normalize_article_heading_html(
            "<h2>Article title</h2>\n<h3>Section</h3>\n<h4>Subsection</h4>",
            "article.pdf",
        );
        assert_eq!(
            normalized,
            "<h2>Article title</h2>\n<h3>Section</h3>\n<p><b>Subsection</b></p>"
        );
        assert!(!normalized.contains("<h1>"));
        assert!(!normalized.contains("<h4>"));
    }

    fn line_from_words(words: &[(&str, f32, bool)]) -> StyledLine {
        let mut positioned_words = Vec::new();
        let mut left = 0.0;
        for (text, gap_before, italic) in words {
            left += *gap_before;
            let mut chars = Vec::new();
            for (index, ch) in text.chars().enumerate() {
                let mut text_char = TextChar::simple(
                    ch,
                    Rect::new(left + index as f32 * 6.0, 20.0, 6.0, 12.0),
                    "Fixture".into(),
                    12.0,
                );
                text_char.is_italic = *italic;
                chars.push(text_char);
            }
            let word = Word::from_chars(chars);
            left += word.bbox.width;
            positioned_words.push(word);
        }
        text_lines_to_styled_lines(vec![TextLine::new(positioned_words)])
            .into_iter()
            .next()
            .expect("fixture has words")
    }

    #[test]
    fn reconstructs_spacing_before_parentheses_even_with_narrow_geometry() {
        let first = line_from_words(&[
            ("элите", 0.0, false),
            ("(если", 0.0, false),
            ("судить", 4.0, false),
            ("по", 4.0, false),
            ("заявлениям", 4.0, false),
            ("президента,", 4.0, false),
            ("например)", 4.0, false),
        ]);
        assert_eq!(
            first.text(),
            "элите (если судить по заявлениям президента, например)"
        );

        let second = line_from_words(&[
            ("руководства", 0.0, false),
            ("и", 4.0, false),
            ("(возможно)", 0.0, false),
            ("в головах", 4.0, false),
            ("политиков,", 4.0, false),
        ]);
        assert_eq!(
            second.text(),
            "руководства и (возможно) в головах политиков,"
        );

        let acronym_parenthetical = line_from_words(&[
            ("Tasnim,", 4.0, false),
            ("Корпус", 4.0, false),
            ("стражей", 4.0, false),
            ("исламской", 4.0, false),
            ("революции", 4.0, false),
            ("Ирана", 4.0, false),
            ("(КСИР)", 0.0, false),
            ("сообщил,", 4.0, false),
        ]);
        assert_eq!(
            acronym_parenthetical.text(),
            "Tasnim, Корпус стражей исламской революции Ирана (КСИР) сообщил,"
        );

        let saudi_oil_report = line_from_words(&[
            ("Саудовская", 4.0, false),
            ("Аравия", 4.0, false),
            ("сообщила", 4.0, false),
            ("Организации", 4.0, false),
            ("стран-экспортёров", 4.0, false),
            ("нефти", 4.0, false),
            ("(ОПЕК),", 0.0, false),
            ("что", 4.0, false),
            ("в", 4.0, false),
            ("октябре", 4.0, false),
            ("она", 4.0, false),
            ("добывала", 4.0, false),
            ("10,6", 4.0, false),
            ("млн", 4.0, false),
            ("баррелей", 4.0, false),
            ("нефти", 4.0, false),
            ("в", 4.0, false),
            ("сутки", 4.0, false),
            ("(б/с),", 0.0, false),
            ("по", 4.0, false),
            ("сравнению", 4.0, false),
            ("с", 4.0, false),
            ("8,372", 0.0, false),
            ("млн", 4.0, false),
            ("б/с", 4.0, false),
            ("в", 4.0, false),
            ("сентябре.", 4.0, false),
        ]);
        assert_eq!(
            saudi_oil_report.text(),
            "Саудовская Аравия сообщила Организации стран-экспортёров нефти (ОПЕК), что в октябре она добывала 10,6 млн баррелей нефти в сутки (б/с), по сравнению с 8,372 млн б/с в сентябре."
        );

        let reported = line_from_words(&[
            ("раз", 4.0, false),
            ("(", 0.0, false),
            ("с", 0.0, false),
            ("точки", 4.0, false),
            ("зрения", 4.0, false),
            ("её", 4.0, false),
            ("авторов", 4.0, false),
            (")", 0.0, false),
            ("находилась", 4.0, false),
        ]);
        assert_eq!(
            reported.text(),
            "раз (с точки зрения её авторов) находилась"
        );

        let second_reported = line_from_words(&[
            ("В", 4.0, false),
            ("этом", 4.0, false),
            ("смысле", 4.0, false),
            ("эффект", 4.0, false),
            ("наглядности", 4.0, false),
            ("должен", 4.0, false),
            ("был", 4.0, false),
            ("(", 0.0, false),
            ("и", 0.0, false),
            ("мог", 4.0, false),
            ("бы)", 4.0, false),
            ("сработать", 4.0, false),
        ]);
        assert_eq!(
            second_reported.text(),
            "В этом смысле эффект наглядности должен был (и мог бы) сработать"
        );

        let third_reported = line_from_words(&[
            ("горящие", 4.0, false),
            ("НПЗ", 4.0, false),
            ("и", 4.0, false),
            ("взорванные", 4.0, false),
            ("мосты", 4.0, false),
            ("—", 4.0, false),
            ("это", 4.0, false),
            ("очень", 4.0, false),
            ("круто", 4.0, false),
            ("(", 0.0, false),
            ("с", 0.0, false),
            ("точки", 4.0, false),
            ("зрения", 4.0, false),
            ("наших", 4.0, false),
            ("оппонентов)", 4.0, false),
            (",", 0.0, false),
            ("но", 4.0, false),
        ]);
        assert_eq!(
            third_reported.text(),
            "горящие НПЗ и взорванные мосты — это очень круто (с точки зрения наших оппонентов), но"
        );

        let punctuation = line_from_words(&[
            ("атаки,", 0.0, false),
            ("например", 4.0, false),
            (")", 0.0, false),
        ]);
        assert_eq!(punctuation.text(), "атаки, например)");

        let language_boundary = line_from_words(&[
            ("Посмотрите", 4.0, false),
            ("(", 0.0, false),
            ("это", 4.0, false),
            ("цитата", 4.0, false),
            ("из", 4.0, false),
            ("Rаpporteur,", 0.0, false),
            ("т.", 4.0, false),
            ("е.", 4.0, false),
            ("самый", 4.0, false),
            ("мейнстримный", 4.0, false),
        ]);
        assert_eq!(
            language_boundary.text(),
            "Посмотрите (это цитата из Rаpporteur, т. е. самый мейнстримный"
        );

        let quoted_boundary = line_from_words(&[
            ("[Прим.", 4.0, false),
            ("Кримсон:", 4.0, false),
            ("под", 4.0, false),
            ("„", 4.0, false),
            ("миром", 0.0, false),
            ("“", 0.0, false),
            ("подразумевается", 0.0, false),
            ("„", 4.0, false),
            ("мир", 0.0, false),
            ("“", 0.0, false),
            ("на", 0.0, false),
            ("лондских", 4.0, false),
            ("условиях],", 4.0, false),
        ]);
        assert_eq!(
            quoted_boundary.text(),
            "[Прим. Кримсон: под „миром“ подразумевается „мир“ на лондских условиях],"
        );

        let quote_before_word = line_from_words(&[
            ("а", 4.0, false),
            ("другой", 4.0, false),
            ("стороне", 4.0, false),
            ("—", 4.0, false),
            ("„ехать“", 4.0, false),
            ("из", 0.0, false),
            ("известного", 4.0, false),
            ("советского", 4.0, false),
            ("анекдота». ", 4.0, false),
        ]);
        assert_eq!(
            quote_before_word.text(),
            "а другой стороне — „ехать“ из известного советского анекдота»."
        );

        let quote_before_words_in_report = line_from_words(&[
            ("Тегеран", 4.0, false),
            ("разрабатывает", 4.0, false),
            ("планы", 4.0, false),
            ("по", 4.0, false),
            ("возможному", 4.0, false),
            ("подрыву", 4.0, false),
            ("„грязной", 4.0, false),
            ("бомбы“", 4.0, false),
            ("в", 0.0, false),
            ("столице", 4.0, false),
            ("США.", 4.0, false),
            ("„Грязная", 4.0, false),
            ("бомба“", 4.0, false),
            ("использует", 0.0, false),
            ("обычные", 4.0, false),
            ("взрывчатые", 4.0, false),
            ("вещества", 4.0, false),
            ("для", 4.0, false),
            ("рассеивания", 4.0, false),
            ("радиоактивных", 4.0, false),
            ("материалов.", 4.0, false),
        ]);
        assert_eq!(
            quote_before_words_in_report.text(),
            "Тегеран разрабатывает планы по возможному подрыву „грязной бомбы“ в столице США. „Грязная бомба“ использует обычные взрывчатые вещества для рассеивания радиоактивных материалов."
        );

        let opening_guillemet = line_from_words(&[
            ("или", 4.0, false),
            ("готовность", 4.0, false),
            ("к", 4.0, false),
            ("отступлению", 4.0, false),
            ("и", 4.0, false),
            ("вообще", 4.0, false),
            ("в", 4.0, false),
            ("целом", 4.0, false),
            ("как", 4.0, false),
            ("«сопливость»,", 0.0, false),
            ("а", 4.0, false),
            ("не", 4.0, false),
            ("благородство", 4.0, false),
            ("или", 4.0, false),
            ("гуманизм.", 4.0, false),
        ]);
        assert_eq!(
            opening_guillemet.text(),
            "или готовность к отступлению и вообще в целом как «сопливость», а не благородство или гуманизм."
        );

        let opening_guillemet_after_preposition = line_from_words(&[
            ("Вот", 4.0, false),
            ("это", 4.0, false),
            ("получается", 4.0, false),
            ("про", 4.0, false),
            ("«суть». ", 0.0, false),
        ]);
        assert_eq!(
            opening_guillemet_after_preposition.text(),
            "Вот это получается про «суть»."
        );

        let opening_guillemet_after_preposition_in_phrase = line_from_words(&[
            ("идущие", 4.0, false),
            ("по", 4.0, false),
            ("«несанкционированным»", 0.0, false),
            ("маршрутам,", 4.0, false),
        ]);
        assert_eq!(
            opening_guillemet_after_preposition_in_phrase.text(),
            "идущие по «несанкционированным» маршрутам,"
        );

        let opening_low_quote = line_from_words(&[
            ("и", 4.0, false),
            ("кто", 4.0, false),
            ("будет", 4.0, false),
            ("платить", 4.0, false),
            ("за", 4.0, false),
            ("„фонды", 0.0, false),
            ("поддержки“", 4.0, false),
            ("новопринятого", 0.0, false),
            ("члена,", 4.0, false),
        ]);
        assert_eq!(
            opening_low_quote.text(),
            "и кто будет платить за „фонды поддержки“ новопринятого члена,"
        );

        let month_year_boundary = line_from_words(&[
            ("Его", 4.0, false),
            ("запустили", 4.0, false),
            ("в", 4.0, false),
            ("марте", 4.0, false),
            ("2026", 0.0, false),
            ("года,", 4.0, false),
        ]);
        assert_eq!(
            month_year_boundary.text(),
            "Его запустили в марте 2026 года,"
        );

        let war_date_boundary = line_from_words(&[
            ("С", 4.0, false),
            ("начала", 4.0, false),
            ("войны", 4.0, false),
            ("28", 0.0, false),
            ("февраля,", 4.0, false),
            ("когда", 4.0, false),
            ("США", 4.0, false),
            ("и", 4.0, false),
            ("Израиль", 4.0, false),
            ("нанесли", 4.0, false),
            ("удары,", 4.0, false),
        ]);
        assert_eq!(
            war_date_boundary.text(),
            "С начала войны 28 февраля, когда США и Израиль нанесли удары,"
        );

        let wildberries = line_from_words(&[
            ("инфраструктуру,", 4.0, false),
            ("такую", 4.0, false),
            ("как", 4.0, false),
            ("Wildberries,", 0.0, false),
            ("на", 4.0, false),
            ("самом", 4.0, false),
            ("деле,", 4.0, false),
            ("вероятно,", 4.0, false),
        ]);
        assert_eq!(
            wildberries.text(),
            "инфраструктуру, такую как Wildberries, на самом деле, вероятно,"
        );

        let number_boundary = line_from_words(&[
            ("Причина,", 4.0, false),
            ("по", 4.0, false),
            ("которой", 4.0, false),
            ("высокопоставленные", 4.0, false),
            ("чиновники", 4.0, false),
            ("Пентагона", 4.0, false),
            ("только", 4.0, false),
            ("после", 4.0, false),
            ("4", 0.0, false),
            ("(!)", 0.0, false),
            ("лет", 4.0, false),
            ("СВО", 4.0, false),
            ("открыли", 4.0, false),
        ]);
        assert_eq!(
            number_boundary.text(),
            "Причина, по которой высокопоставленные чиновники Пентагона только после 4 (!) лет СВО открыли"
        );
    }

    #[test]
    fn reconstructs_reported_russian_spacing_and_preserves_italic_quote() {
        let first = line_from_words(&[
            ("У", 4.0, false),
            ("современной", 4.0, false),
            ("поп", 4.0, false),
            ("-", 0.0, false),
            ("психологии", 0.0, false),
            ("на", 4.0, false),
            ("эту", 4.0, false),
            ("тему", 4.0, false),
            ("имеется", 4.0, false),
            ("сколько", 4.0, false),
            ("угодно", 4.0, false),
            ("воркования", 4.0, false),
            ("вида", 4.0, false),
            ("«надо", 4.0, false),
            ("понять", 4.0, false),
            ("и", 4.0, false),
            ("учесть»,", 4.0, false),
            ("«инерция", 4.0, false),
            ("восприятия»,", 4.0, false),
            ("«привычка", 4.0, false),
            ("к", 4.0, false),
            ("прежнему", 4.0, false),
            ("распределению", 4.0, false),
            ("ролей", 4.0, false),
            ("спаситель", 4.0, true),
            ("—", 4.0, true),
            ("заколдованная", 4.0, true),
            ("жертва", 4.0, true),
            ("»", 0.0, true),
            ("и", 4.0, false),
            ("всё", 4.0, false),
            ("такое.", 4.0, false),
        ]);
        let text = first.text();
        assert_eq!(
            text,
            "У современной поп-психологии на эту тему имеется сколько угодно воркования вида «надо понять и учесть», «инерция восприятия», «привычка к прежнему распределению ролей спаситель — заколдованная жертва» и всё такое."
        );
        let html = lines_to_html(&[vec![first]]);
        assert_eq!(
            html,
            "<p>У современной поп-психологии на эту тему имеется сколько угодно воркования вида «надо понять и учесть», «инерция восприятия», «привычка к прежнему распределению ролей <em>спаситель — заколдованная жертва»</em> и всё такое.</p>"
        );

        let second = line_from_words(&[
            ("Звучит", 4.0, false),
            ("абсолютно", 4.0, false),
            ("по", 4.0, false),
            ("-", 0.0, false),
            ("идиотски,", 0.0, false),
            ("бессмысленно,", 4.0, false),
            ("беспощадно,", 4.0, false),
            ("ужасно", 4.0, false),
            ("и", 4.0, false),
            ("отвратительно.", 4.0, false),
            ("Но", 4.0, false),
            ("именно", 4.0, false),
            ("этим", 4.0, false),
            ("занимались", 4.0, false),
            ("примитивные", 4.0, false),
            ("племена", 4.0, false),
            ("Австралии", 4.0, false),
            ("до", 4.0, false),
            ("самого", 4.0, false),
            ("прихода", 4.0, false),
            ("европейцев", 4.0, false),
            ("(и,", 4.0, false),
            ("возможно,", 4.0, false),
            ("мы", 4.0, false),
            ("не", 4.0, false),
            ("погрешим", 4.0, false),
            ("против", 4.0, false),
            ("истины,", 4.0, false),
            ("предположив,", 4.0, false),
            ("что", 4.0, false),
            ("не", 4.0, false),
            ("в", 4.0, false),
            ("последнюю", 4.0, false),
            ("очередь", 4.0, false),
            ("благодаря", 4.0, false),
            ("этому", 4.0, false),
            ("идиотизму", 4.0, false),
            ("европейцы", 4.0, false),
            ("застали", 4.0, false),
            ("аборигенов", 4.0, false),
            ("в", 4.0, false),
            ("худшем,", 4.0, false),
            ("кажется,", 4.0, false),
            ("культурно", 4.0, false),
            ("-", 0.0, false),
            ("техническом", 0.0, false),
            ("состоянии,", 4.0, false),
            ("чем", 4.0, false),
            ("кого", 4.0, false),
            ("бы", 4.0, false),
            ("то", 4.0, false),
            ("ни", 4.0, false),
            ("было", 4.0, false),
            ("из", 4.0, false),
            ("встретившихся", 4.0, false),
            ("им", 4.0, false),
            ("дикарей).", 4.0, false),
        ]);
        assert_eq!(
            second.text(),
            "Звучит абсолютно по-идиотски, бессмысленно, беспощадно, ужасно и отвратительно. Но именно этим занимались примитивные племена Австралии до самого прихода европейцев (и, возможно, мы не погрешим против истины, предположив, что не в последнюю очередь благодаря этому идиотизму европейцы застали аборигенов в худшем, кажется, культурно-техническом состоянии, чем кого бы то ни было из встретившихся им дикарей)."
        );
        assert_eq!(
            lines_to_html(&[vec![second]]),
            "<p>Звучит абсолютно по-идиотски, бессмысленно, беспощадно, ужасно и отвратительно. Но именно этим занимались примитивные племена Австралии до самого прихода европейцев (и, возможно, мы не погрешим против истины, предположив, что не в последнюю очередь благодаря этому идиотизму европейцы застали аборигенов в худшем, кажется, культурно-техническом состоянии, чем кого бы то ни было из встретившихся им дикарей).</p>"
        );
    }

    #[test]
    fn preserves_bold_word_metadata_through_html_rendering() {
        let make_word = |text: &str, left: f32, weight: FontWeight| {
            let chars = text
                .chars()
                .enumerate()
                .map(|(index, ch)| {
                    let mut text_char = TextChar::simple(
                        ch,
                        Rect::new(left + index as f32 * 6.0, 20.0, 6.0, 12.0),
                        "Fixture".into(),
                        12.0,
                    );
                    text_char.font_weight = weight;
                    text_char
                })
                .collect();
            Word::from_chars(chars)
        };
        let words = vec![
            make_word("Слово", 0.0, FontWeight::Normal),
            make_word("важно", 42.0, FontWeight::Bold),
            make_word("здесь.", 84.0, FontWeight::Normal),
        ];
        let lines = text_lines_to_styled_lines(vec![TextLine::new(words)]);
        assert_eq!(lines[0].runs[1].text, " ");
        assert!(!lines[0].runs[1].bold);
        assert_eq!(lines[0].runs[2].text, "важно");
        assert!(lines[0].runs[2].bold);

        let html = lines_to_html(&[lines]);
        assert_eq!(html, "<p>Слово <strong>важно</strong> здесь.</p>");
    }

    #[test]
    fn word_separator_uses_layout_for_spaces_and_text_for_punctuation() {
        assert_eq!(
            line_from_words(&[("два", 0.0, false), ("слова", 3.0, false)]).text(),
            "два слова"
        );
        assert_eq!(
            line_from_words(&[("слово", 8.0, false), (",", 0.0, false), ("»", 0.0, false)]).text(),
            "слово,»"
        );
        assert_eq!(
            line_from_words(&[
                ("по", 8.0, false),
                ("-", 8.0, false),
                ("идиотски", 0.0, false)
            ])
            .text(),
            "по-идиотски"
        );
        assert_eq!(
            line_from_words(&[("«", 8.0, false), ("слово", 0.0, false)]).text(),
            "«слово"
        );
    }

    #[test]
    fn renders_bold_italic_combined_and_unstyled_runs_safely() {
        let mut runs = Vec::new();
        push_styled_char(&mut runs, '<', true, false);
        let runs = vec![
            runs.pop()
                .map(|mut run| {
                    run.text.push_str("bold>");
                    run
                })
                .unwrap(),
            StyledRun {
                text: "italic".into(),
                bold: false,
                italic: true,
            },
            StyledRun {
                text: "both".into(),
                bold: true,
                italic: true,
            },
            StyledRun {
                text: "plain & safe".into(),
                bold: false,
                italic: false,
            },
        ];
        assert_eq!(
            super::styled_runs_html(&runs),
            "<strong>&lt;bold&gt;</strong><em>italic<strong>both</strong></em>plain &amp; safe"
        );
    }

    #[test]
    fn wraps_indented_technical_notice_blocks_in_one_blockquote() {
        let mut notice = line("Традиционные технические предуведомления:", 12.0);
        notice.left = 70.0;
        let mut continuation = line("Для новых читателей: начинайте с этого текста.", 12.0);
        continuation.left = 70.0;
        continuation.gap_before = 32.0;
        let mut following = line("Обычный текст после предуведомления.", 12.0);
        following.left = 50.0;
        following.gap_before = 32.0;
        let html = lines_to_html(&[vec![
            line("Начало статьи.", 12.0),
            notice,
            continuation,
            following,
        ]]);
        assert!(html.contains(
            "<blockquote><p>Традиционные технические предуведомления:</p>\n<p>Для новых читателей: начинайте с этого текста.</p></blockquote>"
        ), "{html}");
        assert!(
            html.ends_with("<p>Обычный текст после предуведомления.</p>"),
            "{html}"
        );
    }

    #[test]
    fn preserves_compounds_split_across_lines_and_ordinary_wrapped_spaces() {
        let pages = vec![vec![
            line(
                "В конце спича рассказчик предложил добавить ему и совместно, по-",
                12.0,
            ),
            line("товарищески, приобрести и употребить беленькую.", 12.0),
            line("То есть, как бы героя ни кидало по жизни, чем-", 12.0),
            line(
                "нибудь нужным он занимался неизменно — в любую погоду.",
                12.0,
            ),
            line("В качестве объяснения-", 12.0),
            line("мастерключа напечатана формула.", 12.0),
            line("который ему обещали проповедники-", 12.0),
            line("фундаменталисты (диспенсационалисты).", 12.0),
            line("Обычный перенос строки", 12.0),
            line("должен сохранить пробел.", 12.0),
        ]];
        let expected = "В конце спича рассказчик предложил добавить ему и совместно, по-товарищески, приобрести и употребить беленькую. То есть, как бы героя ни кидало по жизни, чем-нибудь нужным он занимался неизменно — в любую погоду. В качестве объяснения-мастерключа напечатана формула. который ему обещали проповедники-фундаменталисты (диспенсационалисты). Обычный перенос строки должен сохранить пробел.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn preserves_reported_lexical_hyphens_across_same_page_and_page_boundary_wraps() {
        let compounds = [
            ("во", "вторых", "во-вторых"),
            ("какой", "либо", "какой-либо"),
            ("государств", "членов", "государств-членов"),
            ("Украина", "Россия", "Украина-Россия"),
            ("Косиняк", "Камыш", "Косиняк-Камыш"),
            ("Эр", "Рияде", "Эр-Рияде"),
        ];

        for (left, right, compound) in compounds {
            let first_line = format!("В тексте {left}-");
            let second_line = format!("{right} встречается далее.");
            let expected = format!("В тексте {compound} встречается далее.");

            let same_page = vec![vec![line(&first_line, 12.0), line(&second_line, 12.0)]];
            assert_eq!(normalize_text(&pages_to_text(&same_page)), expected);
            assert_eq!(lines_to_html(&same_page), format!("<p>{expected}</p>"));

            let page_boundary = vec![
                vec![line(&first_line, 12.0)],
                vec![line(&second_line, 12.0)],
            ];
            assert_eq!(normalize_text(&pages_to_text(&page_boundary)), expected);
            assert_eq!(lines_to_html(&page_boundary), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn russian_lexicon_classifies_only_confirmed_discretionary_hyphens() {
        let dictionary =
            RUSSIAN_DICTIONARY.get_or_init(|| Dictionary::new(RUSSIAN_AFFIXES, RUSSIAN_WORDS).ok());
        let Some(dictionary) = dictionary.as_ref() else {
            panic!("bundled Russian Hunspell dictionary must parse");
        };
        assert!(dictionary.check("пристрастились"));
        assert!(!dictionary.check("пристрасти-лись"));
        assert!(discretionary_line_hyphen("пристрасти-", "лись"));
        assert!(dictionary.check("достопримечательностями"));
        assert!(discretionary_line_hyphen("достопримечатель-", "ностями"));

        // The joined spelling is not in the lexicon, so preserve the boundary
        // hyphen instead of corrupting an unknown word.
        assert!(!dictionary.check("вовторых"));
        assert!(!discretionary_line_hyphen("во-", "вторых"));
        assert!(lexical_line_hyphen("неизвестнослово-", "неизвестнаячасть"));
        assert!(discretionary_line_hyphen("frozen-", "thawed"));
        assert!(discretionary_line_hyphen("Rаpporteur-", "other"));

        assert!(!preserve_russian_hyphen(true, false));
        assert!(preserve_russian_hyphen(false, true));
        assert!(preserve_russian_hyphen(true, true));
        assert!(preserve_russian_hyphen(false, false));
    }

    #[test]
    fn removes_discretionary_hyphens_from_reported_line_endings_in_text_and_html() {
        let extracted = finalize_pages(
            vec![vec![
                line_from_words(&[("пристрасти", 0.0, false), ("-", 0.0, false)]),
                line_from_words(&[
                    ("лись", 0.0, false),
                    ("к", 4.0, false),
                    ("портикам,", 4.0, false),
                    ("термам", 4.0, false),
                    ("и", 4.0, false),
                    ("изысканным", 4.0, false),
                    ("пиршествам.", 4.0, false),
                ]),
                line_from_words(&[("неискушен", 0.0, false), ("-", 0.0, false)]),
                line_from_words(&[
                    ("ными", 0.0, false),
                    ("и", 4.0, false),
                    ("простодушными,", 4.0, false),
                    ("образованностью", 4.0, false),
                    ("и", 4.0, false),
                    ("просвещённостью.", 4.0, false),
                ]),
            ]],
            1,
        )
        .unwrap();

        for text in ["пристрастились", "неискушенными"] {
            assert!(
                extracted.full_text.contains(text),
                "{}",
                extracted.full_text
            );
            assert!(extracted.html.contains(text), "{}", extracted.html);
        }
        assert!(!extracted.full_text.contains("пристрасти-лись"));
        assert!(!extracted.full_text.contains("неискушен-ными"));
    }

    #[test]
    fn joins_the_reported_explanation_wrap_in_final_extracted_text_and_html() {
        // Captured line split from the supplied PDF: page 138 ends the line after "объяснения-".
        let extracted = finalize_pages(
            vec![vec![
                line("в качестве объяснения-", 12.0),
                line("мастерключа её следующая формула:", 12.0),
                line("Обычная строка продолжается", 12.0),
                line("следующим словом.", 12.0),
            ]],
            1,
        )
        .unwrap();

        assert!(
            extracted
                .full_text
                .contains("объяснения-мастерключа её следующая формула:")
        );
        assert!(
            extracted
                .html
                .contains("объяснения-мастерключа её следующая формула:")
        );
        assert!(
            extracted
                .full_text
                .contains("Обычная строка продолжается следующим словом.")
        );
        assert!(
            extracted
                .html
                .contains("Обычная строка продолжается следующим словом.")
        );
    }

    #[test]
    fn joins_a_prose_paragraph_continuing_across_pages() {
        let pages = vec![
            vec![line(
                "Вот такой-то псих с накаченной на него поверх системой ложных представлений о себе — это третий вариант",
                12.0,
            )],
            vec![line(
                "возможного гражданина вашей утопии. Или антиутопии, или хрен вас знает, сами разбирайтесь.",
                12.0,
            )],
        ];
        let expected = "Вот такой-то псих с накаченной на него поверх системой ложных представлений о себе — это третий вариант возможного гражданина вашей утопии. Или антиутопии, или хрен вас знает, сами разбирайтесь.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn joins_em_dash_continuation_across_pages_in_text_and_html() {
        let pages = vec![
            vec![supplied_pdf_body_line("Копить деньги и бриться")],
            vec![supplied_pdf_body_line(
                "— вещи в равной степени необходимые",
            )],
        ];
        let expected = "Копить деньги и бриться — вещи в равной степени необходимые";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn joins_recognized_abbreviation_continuations_across_pages() {
        let cases = [
            (
                "Также почти 70% этих ув.",
                "россиян приобрели в среднем каждый по три игрули",
            ),
            (
                "Можно использовать и другие способы, т. д.",
                "если они продолжают ту же мысль.",
            ),
            (
                "В первую очередь стоит отметить ценность стартового тезиса ув.",
                "Собеседника. Идея продолжает прежнюю мысль.",
            ),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }

        let completed_pages = vec![
            vec![supplied_pdf_body_line("Первый абзац полностью завершен.")],
            vec![supplied_pdf_body_line("Следующий абзац начинается здесь.")],
        ];
        assert_eq!(
            normalize_text(&pages_to_text(&completed_pages)),
            "Первый абзац полностью завершен.\n\nСледующий абзац начинается здесь."
        );
        assert_eq!(
            lines_to_html(&completed_pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>Следующий абзац начинается здесь.</p>"
        );
    }

    #[test]
    fn joins_uppercase_quoted_continuation_across_pages_and_preserves_bold() {
        let first = StyledLine {
            runs: vec![
                StyledRun {
                    text: "ранняя весна. ".into(),
                    bold: false,
                    italic: false,
                },
                StyledRun {
                    text: "Автору в этом случае 18 лет. Автор имеет погоняло".into(),
                    bold: true,
                    italic: false,
                },
            ],
            size: 12.0,
            gap_before: 0.0,
            left: 50.0,
            y: 0.0,

            quote_member: false,
        };
        let second = StyledLine {
            runs: vec![
                StyledRun {
                    text: "«Сверчок»".into(),
                    bold: true,
                    italic: false,
                },
                StyledRun {
                    text: " по причине своей неугомонной говорливости.".into(),
                    bold: false,
                    italic: false,
                },
            ],
            size: 12.0,
            gap_before: 0.0,
            left: 50.0,
            y: 0.0,

            quote_member: false,
        };
        let pages = vec![vec![first], vec![second]];

        let html = lines_and_images_to_html(&pages, &[vec![], vec![]]);
        assert_eq!(
            html,
            "<p>ранняя весна. <strong>Автору в этом случае 18 лет. Автор имеет погоняло «Сверчок»</strong> по причине своей неугомонной говорливости.</p>"
        );
        let plain_text = normalize_text(&pages_to_text(&pages));
        assert!(
            plain_text.contains("погоняло «Сверчок» по причине"),
            "{plain_text}"
        );

        let completed = vec![
            vec![line("Законченное предложение.", 12.0)],
            vec![line("«Новая мысль» начинается здесь.", 12.0)],
        ];
        let separated_html = lines_and_images_to_html(&completed, &[vec![], vec![]]);
        assert_eq!(
            separated_html,
            "<p>Законченное предложение.</p>\n<p>«Новая мысль» начинается здесь.</p>"
        );
        assert!(normalize_text(&pages_to_text(&completed)).contains("\n\n"));
    }

    #[test]
    fn joins_page_continuation_when_first_word_is_emphasized() {
        let pages = vec![
            vec![line("уже отвечалось, потому что", 15.0)],
            vec![StyledLine {
                runs: vec![
                    StyledRun {
                        text: "любой".into(),
                        bold: false,
                        italic: true,
                    },
                    StyledRun {
                        text: " вопрос есть вопрос добра и зла.".into(),
                        bold: false,
                        italic: false,
                    },
                ],
                size: 15.0,
                gap_before: 0.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            }],
        ];
        let expected = "уже отвечалось, потому что любой вопрос есть вопрос добра и зла.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(
            lines_to_html(&pages),
            "<p>уже отвечалось, потому что <em>любой</em> вопрос есть вопрос добра и зла.</p>"
        );
    }

    #[test]
    fn preserves_a_real_paragraph_boundary_across_pages() {
        let pages = vec![
            vec![line("Первый абзац полностью завершен.", 12.0)],
            vec![line("Следующий абзац начинается здесь.", 12.0)],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Первый абзац полностью завершен.\n\nСледующий абзац начинается здесь."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>Следующий абзац начинается здесь.</p>"
        );
    }

    #[test]
    fn joins_parenthetical_continuation_across_pages_but_keeps_completed_boundary() {
        let continuation_pages = vec![
            vec![line(
                "Это по идее не служение, а самообслуживание — и на практике",
                12.0,
            )],
            vec![line(
                "(просто напоминаю статистику) данный лайфстайл приводит к росту тревог.",
                12.0,
            )],
        ];
        let expected = "Это по идее не служение, а самообслуживание — и на практике (просто напоминаю статистику) данный лайфстайл приводит к росту тревог.";
        assert_eq!(
            normalize_text(&pages_to_text(&continuation_pages)),
            expected
        );
        assert_eq!(
            lines_to_html(&continuation_pages),
            format!("<p>{expected}</p>")
        );

        let completed_pages = vec![
            vec![line("Первый абзац полностью завершен.", 12.0)],
            vec![line("(Это отдельное пояснение.)", 12.0)],
        ];
        assert_eq!(
            normalize_text(&pages_to_text(&completed_pages)),
            "Первый абзац полностью завершен.\n\n(Это отдельное пояснение.)"
        );
        assert_eq!(
            lines_to_html(&completed_pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>(Это отдельное пояснение.)</p>"
        );
    }

    #[test]
    fn joins_reported_parenthetical_page_continuation_in_text_and_html() {
        let first_page = "Осознанность&Саморазвитие же суть россыпь полутерапевтических- полуколдуских (соотношение может сильно варьироваться) практик, чья финальная задача, она же высшая ценность, состоит в «чувствовать себя хорошо». Это по идее не служение, а самообслуживание — и на практике";
        let second_page = "(просто напоминаю статистику) данный лайфстайл приводит не к снижению, а к росту тревог и случаев душевных расстройств.";
        let pages = vec![vec![line(first_page, 12.0)], vec![line(second_page, 12.0)]];
        let expected = format!("{first_page} {second_page}");

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(
            lines_to_html(&pages),
            format!("<p>{}</p>", expected.replace('&', "&amp;"))
        );
    }

    #[test]
    fn joins_uppercase_page_continuations_in_text_and_html() {
        let cases = [
            (
                "... посадить некоторых и напугать многих представителей группы",
                "Вэнса, Тиля, Маска и всех остальных «прагматиков».",
            ),
            (
                "... случае реализации конкретных действий или бездействий в адрес Пекина (Москвы,",
                "Тегерана и т. д., причём нужно ещё понимать...",
            ),
            (
                "... ибо если вы помогаете Его",
                "Превосходительству Генерал-Адмиралу Аладдину",
            ),
            (
                "... «самое безопасное место для форсирования",
                "Мары» (спойлер — это участок на границе Кении и Танзании",
            ),
            (
                "... в интернете наш король контента — не ежегодные послания покойного",
                "Баффетта акционерам и не уроки китайского",
            ),
            (
                "...что в упомянутом ув. Петром",
                "Риме. Речь, естественно, об Акта Диурна",
            ),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn joins_multi_part_proper_names_across_page_boundaries() {
        let cases = [
            (
                "Как мы знаем из фильма, Гай Юлий Цезарь",
                "Август Германик пришёл к власти.",
            ),
            (
                "В музыке особенно известен Иоганн Себастьян",
                "Бах, родившийся в Германии.",
            ),
            (
                "Работы французского художника Пьер",
                "Огюст Ренуар выставлялись во многих музеях.",
            ),
            ("В русской литературе известен поэт Александр", "Пушкин."),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn keeps_page_boundary_when_capitalized_words_do_not_form_name_sequence() {
        let cases = [(
            "Предыдущий абзац завершил Гай Юлий Цезарь.",
            "Август Германик пришёл к власти.",
        )];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first}\n\n{second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(
                lines_to_html(&pages),
                format!("<p>{first}</p>\n<p>{second}</p>")
            );
        }

        let previous = supplied_pdf_body_line("Предыдущий рассказчик упомянул Пушкин");
        let mut next = supplied_pdf_body_line("Но началась новая тема.");
        next.left += next.size;
        let pages = vec![vec![previous], vec![next]];
        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий рассказчик упомянул Пушкин\n\nНо началась новая тема."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий рассказчик упомянул Пушкин</p>\n<p>Но началась новая тема.</p>"
        );
    }

    #[test]
    fn joins_unfinished_uppercase_complement_across_pages_but_keeps_completed_sentence_separate() {
        let first = "Конечно, на Балтике давненько не видали цунами. Конечно, бояться";
        let second = "Фукусимы-на-Одере примерно то же, что бояться крокодилов в Енисее.";
        let pages = vec![
            vec![supplied_pdf_body_line(first)],
            vec![supplied_pdf_body_line(second)],
        ];
        let expected = format!("{first} {second}");

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));

        let completed_pages = vec![
            vec![supplied_pdf_body_line(
                "Предыдущий абзац полностью завершён.",
            )],
            vec![supplied_pdf_body_line(
                "Фукусимы-на-Одере начинается новый абзац.",
            )],
        ];
        assert_eq!(
            normalize_text(&pages_to_text(&completed_pages)),
            "Предыдущий абзац полностью завершён.\n\nФукусимы-на-Одере начинается новый абзац."
        );
        assert_eq!(
            lines_to_html(&completed_pages),
            "<p>Предыдущий абзац полностью завершён.</p>\n<p>Фукусимы-на-Одере начинается новый абзац.</p>"
        );
    }

    #[test]
    fn joins_reported_quoted_page_boundary_continuations_in_text_and_html() {
        let cases = [
            (
                "Суть: в американской элите (и это транспартийный феномен) есть два крупных",
                "«идеологических» течения в зависимости от того, какую стратегию они хотят реализовать в отношении",
            ),
            (
                "В практическом смысле это очень хорошая ситуация для нас с вами, потому что в американском элитном (медийном, экспертном) сознании не могут одновременно",
                "«гореть» несколько тем. Всегда главные конфликты, «темки», бабки, привилегии, карьерные риски и карьерные перспективы",
            ),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn preserves_page_boundary_before_new_quoted_paragraph_after_completed_sentence() {
        let pages = vec![
            vec![supplied_pdf_body_line(
                "Предыдущий абзац полностью завершен.",
            )],
            vec![supplied_pdf_body_line("«Это новая тема.»")],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий абзац полностью завершен.\n\n«Это новая тема.»"
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий абзац полностью завершен.</p>\n<p>«Это новая тема.»</p>"
        );
    }

    #[test]
    fn preserves_page_boundary_before_em_dash_paragraph_after_completed_sentence() {
        let pages = vec![
            vec![supplied_pdf_body_line(
                "Предыдущий абзац полностью завершён.",
            )],
            vec![supplied_pdf_body_line("— Это новая мысль.")],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий абзац полностью завершён.\n\n— Это новая мысль."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий абзац полностью завершён.</p>\n<p>— Это новая мысль.</p>"
        );
    }

    #[test]
    fn preserves_page_boundary_after_completed_link_before_uppercase_paragraph() {
        let pages = vec![
            vec![line(
                "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225",
                12.0,
            )],
            vec![line("Традиционно напоминаю несколько моментов:", 12.0)],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225\n\nТрадиционно напоминаю несколько моментов:"
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий апдейт тут -&gt; sponsr.ru/crimsonanalytics/172225</p>\n<p>Традиционно напоминаю несколько моментов:</p>"
        );
    }

    #[test]
    fn joins_sentence_continuation_across_large_within_page_gap_in_text_and_html() {
        let first = line(
            "Нужно всей планетой платить очень много денег зелёным спасителям,",
            15.0,
        );
        let mut continuation = line(
            "а доказательством их эффективности будет то, что напророченная ими же всеобщая гибель не состоится.",
            15.0,
        );
        continuation.gap_before = 39.0;
        let pages = vec![vec![first, continuation]];
        let expected = "Нужно всей планетой платить очень много денег зелёным спасителям, а доказательством их эффективности будет то, что напророченная ими же всеобщая гибель не состоится.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn joins_quoted_continuations_across_large_within_page_gaps_in_text_and_html() {
        let cases = [
            (
                "... есть два крупных",
                "«идеологических» течения в зависимости от того, какую стратегию они хотят реализовать в отношении",
            ),
            (
                "... потому что в американском элитном (медийном, экспертном) сознании не могут одновременно",
                "«гореть» несколько тем. Всегда главные конфликты, «темки», бабки, привилегии, карьерные риски и карьерные",
            ),
        ];

        for (first, second) in cases {
            let mut continuation = line(second, 15.0);
            continuation.gap_before = 39.0;
            let pages = vec![vec![line(first, 15.0), continuation]];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn joins_reported_honorific_continuations_in_text_and_html() {
        let cases = [
            (
                "Понедельник, ув. друзья, и в кабине «Орбитального экспресса» ув.",
                "Александр Романов с захватывающим вопросом о вопросах.",
            ),
            (
                "В первую очередь стоит отметить ценность стартового тезиса ув.",
                "Собеседника. Идея «геноцида неизвестности», наступившего сейчас, безусловно соответствует",
            ),
        ];

        for (first, second) in cases {
            let mut continuation = line(second, 15.0);
            continuation.gap_before = 39.0;
            let pages = vec![vec![line(first, 15.0), continuation]];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn joins_abbreviation_continuation_across_large_gap_only_with_compatible_layout() {
        let first = line("Также почти 70% этих ув.", 15.0);
        let mut continuation = line("россиян приобрели в среднем каждый по три игрули.", 15.0);
        continuation.gap_before = 39.0;
        let pages = vec![vec![first.clone(), continuation.clone()]];
        let expected = "Также почти 70% этих ув. россиян приобрели в среднем каждый по три игрули.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));

        let mut mismatched_style = continuation.clone();
        mismatched_style.runs[0].bold = true;
        assert!(!large_gap_continues_sentence(&first, &mismatched_style));

        let mut mismatched_alignment = continuation;
        mismatched_alignment.left += 60.0;
        assert!(!large_gap_continues_sentence(&first, &mismatched_alignment));
    }

    #[test]
    fn keeps_large_gap_after_completed_sentence_as_paragraph_boundary() {
        let first = line("Первый абзац полностью завершен.", 15.0);
        let mut next_paragraph = line("Следующий абзац начинается здесь.", 15.0);
        next_paragraph.gap_before = 39.0;
        let pages = vec![vec![first, next_paragraph]];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Первый абзац полностью завершен.\n\nСледующий абзац начинается здесь."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>Следующий абзац начинается здесь.</p>"
        );

        let mut quoted_new_paragraph = line("«Это отдельная мысль.»", 15.0);
        quoted_new_paragraph.gap_before = 39.0;
        let pages = vec![vec![
            line("Первый абзац полностью завершен.", 15.0),
            quoted_new_paragraph,
        ]];
        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Первый абзац полностью завершен.\n\n«Это отдельная мысль.»"
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>«Это отдельная мысль.»</p>"
        );
    }

    #[test]
    fn merges_same_style_runs_across_whitespace_only_run() {
        let runs = vec![
            StyledRun {
                text: "06.11.2026".into(),
                bold: true,
                italic: false,
            },
            StyledRun {
                text: " ".into(),
                bold: false,
                italic: false,
            },
            StyledRun {
                text: "12:12".into(),
                bold: true,
                italic: false,
            },
        ];
        assert_eq!(
            super::styled_runs_html(&runs),
            "<strong>06.11.2026 12:12</strong>"
        );
    }

    #[test]
    fn merges_italic_runs_around_nested_bold_and_keeps_paragraph_breaks() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Attribution text".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 0.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "«Техас — крупнейший ".into(),
                    bold: false,
                    italic: true,
                }],
                size: 12.0,
                gap_before: 32.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![
                    StyledRun {
                        text: "красный".into(),
                        bold: true,
                        italic: true,
                    },
                    StyledRun {
                        text: " штат в стране.".into(),
                        bold: false,
                        italic: true,
                    },
                ],
                size: 12.0,
                gap_before: 16.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Демократ Джеймс Таларико".into(),
                    bold: false,
                    italic: true,
                }],
                size: 12.0,
                gap_before: 32.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        assert_eq!(
            lines_to_html(&[page]),
            "<p>Attribution text</p>\n<p><em>«Техас — крупнейший <strong>красный</strong> штат в стране.</em></p>\n<p><em>Демократ Джеймс Таларико</em></p>"
        );
    }

    #[test]
    fn wrapped_document_title_is_one_h2() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Ядерный Ливан. Путеводитель по".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 0.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "выборам и будущему США".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 27.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Сегодня для нас нет ничего актуальней сдвигов.".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 40.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert!(
            html.starts_with(
                "<h2><strong>Ядерный Ливан. Путеводитель по выборам и будущему США</strong></h2>"
            ),
            "{html}"
        );
        assert!(!html.contains("<h2><strong>выборам"), "{html}");
        assert!(
            html.contains("<p>Сегодня для нас нет ничего актуальней сдвигов.</p>"),
            "{html}"
        );
    }

    #[test]
    fn opening_title_merges_bold_continuation_and_keeps_lead_separate() {
        let mut bold_title_line = line("Трамп", 36.0);
        bold_title_line.runs[0].bold = true;
        bold_title_line.gap_before = 44.0;
        let mut lead = line("Сегодня для нас нет ничего актуальней судеб.", 23.0);
        lead.gap_before = 62.0;
        let html = lines_to_html(&[vec![
            line("Рухнувшие империи объясняют, зачем нужен", 36.0),
            bold_title_line,
            lead,
        ]]);

        assert_eq!(
            html,
            "<h2>Рухнувшие империи объясняют, зачем нужен <strong>Трамп</strong></h2>\n<p>Сегодня для нас нет ничего актуальней судеб.</p>"
        );
    }

    #[test]
    fn opening_title_does_not_merge_bold_block_after_large_gap() {
        let mut separate_block = line("Трамп", 36.0);
        separate_block.runs[0].bold = true;
        separate_block.gap_before = 70.0;
        let html = lines_to_html(&[vec![
            line("Рухнувшие империи объясняют, зачем нужен", 36.0),
            separate_block,
            line("Сегодня для нас нет ничего актуальней судеб.", 23.0),
            line(
                "Прекрасное утро, ув. друзья, чтобы спокойно порассуждать.",
                23.0,
            ),
        ]]);

        assert!(
            html.starts_with("<h2>Рухнувшие империи объясняют, зачем нужен</h2>"),
            "{html}"
        );
        assert!(html.contains("<h3><strong>Трамп</strong></h3>"), "{html}");
        assert!(
            html.contains("<p>Сегодня для нас нет ничего актуальней судеб."),
            "{html}"
        );
    }

    #[test]
    fn wrapped_bracketed_title_merges_across_style_changes_but_stops_before_disclaimer() {
        let title = "[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты";
        let mut first = line("[Новостной деск] Новый импичмент Трампу,", 22.0);
        first.runs[0].bold = true;
        let second = line(
            "дуализм позиции Путина, сколько и кому заплатили за «голову»",
            22.0,
        );
        let mut third = line(
            "Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники",
            22.0,
        );
        third.runs[0].italic = true;
        let fourth = line("гражданской войны внутри американской силовой элиты", 22.0);
        let mut disclaimer = line("**это не инвестиционные рекомендации**", 14.0);
        disclaimer.runs[0].bold = true;
        let lead = line("Сразу к делу, дорогие коллеги.", 12.0);
        let mut page = vec![first, second, third, fourth, disclaimer, lead];

        let html = lines_to_html(&[page.clone()]);
        assert_eq!(html.matches("<h2>").count(), 1, "{html}");
        assert!(!html.contains("<h1>"), "{html}");
        assert!(!html.contains("<h4>"), "{html}");
        let plain_html = super::strip_html_tags(&html);
        assert_eq!(plain_html.matches(title).count(), 1, "{html}");
        assert!(
            html.contains("<p><strong>**это не инвестиционные рекомендации**</strong></p>"),
            "{html}"
        );
        assert!(
            html.contains("<p>Сразу к делу, дорогие коллеги.</p>"),
            "{html}"
        );

        super::merge_wrapped_title_lines(std::slice::from_mut(&mut page));

        assert_eq!(page[0].text(), title);
        assert_eq!(page[1].text(), "**это не инвестиционные рекомендации**");
        assert_eq!(page[2].text(), "Сразу к делу, дорогие коллеги.");
    }

    #[test]
    fn wrapped_top_level_headline_is_one_h2() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "06.11.2026 12:12".into(),
                    bold: true,
                    italic: false,
                }],
                size: 14.0,
                gap_before: 0.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Дмитриев у Трампов, трудности у".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 35.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "танкеров, мегаполисы США у".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 26.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "социалистов".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 26.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "У Европы кризис жанра".into(),
                    bold: true,
                    italic: false,
                }],
                size: 16.0,
                gap_before: 40.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Body text".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 36.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert!(
            html.contains("<h2><strong>06.11.2026 12:12</strong></h2>"),
            "{html}"
        );
        assert!(html.contains("<h3><strong>Дмитриев у Трампов, трудности у танкеров, мегаполисы США у социалистов</strong></h3>"), "{html}");
        assert!(
            html.contains("<p><b>У Европы кризис жанра</b></p>"),
            "{html}"
        );
    }

    #[test]
    fn detects_heading_hierarchy_and_keeps_body_as_paragraphs() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Document title".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 0.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Section".into(),
                    bold: true,
                    italic: false,
                }],
                size: 16.0,
                gap_before: 16.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Body text".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 16.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert_eq!(
            html,
            "<h2><strong>Document title</strong></h2>\n<h3><strong>Section</strong></h3>\n<p>Body text</p>"
        );
        assert!(!html.contains("<h1>"), "{html}");
        assert!(!html.contains("<h4>"), "{html}");
    }

    #[test]
    fn prominent_prose_stays_a_paragraph_without_heading_typography() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Document title".into(),
                    bold: true,
                    italic: false,
                }],
                size: 24.0,
                gap_before: 0.0,
                left: 50.0,
            y: 0.0,

                quote_member: false,},
            line("Ordinary body text establishes the common font size.", 12.0),
            StyledLine {
                runs: vec![StyledRun {
                    text: "Здесь уместно вспомнить нашу собственную недавнюю историю, в ходе которой под занавес 90-х как бы из ниоткуда явился В. В. Путин, воспитанник специфической профессиональной школы.".into(),
                    bold: false,
                    italic: false,
                }],
                size: 14.0,
                gap_before: 36.0,
                left: 50.0,
            y: 0.0,

                quote_member: false,},
            line("More ordinary body text follows the prominent paragraph.", 12.0),
        ];

        let html = lines_to_html(&[page]);
        assert!(
            html.starts_with("<h2><strong>Document title</strong></h2>"),
            "{html}"
        );
        assert!(
            html.contains("<p>Здесь уместно вспомнить нашу собственную недавнюю историю"),
            "{html}"
        );
        assert!(!html.contains("<h2>Здесь уместно вспомнить"), "{html}");
    }

    #[test]
    fn lowercase_continuation_is_not_promoted_to_a_bold_heading() {
        let previous = line(
            "Впрочем, главной новостью с международно-дипломатического фронта, за не имением лучших, нам представляется занятный призыв двух",
            12.0,
        );
        let continuation = line(
            "прокиевских европейских руководителей к Киеву. Согласно France24:",
            12.0,
        );
        let mut page = vec![line("Document title", 20.0)];
        page.extend([
            line("Common body size one", 10.0),
            line("Common body size two", 10.0),
            line("Common body size three", 10.0),
            previous.clone(),
            continuation.clone(),
        ]);

        let html = lines_to_html(&[page.clone()]);
        let joined = format!("{} {}", previous.text(), continuation.text());
        assert!(html.contains(&joined), "{html}");
        assert!(!html.contains("<h3>прокиевских"), "{html}");
        assert!(!html.contains("<p><b>прокиевских"), "{html}");
        assert!(!html.contains("<strong>прокиевских"), "{html}");

        let mut genuinely_bold = continuation.clone();
        genuinely_bold.runs[0].bold = true;
        let bold_html = lines_to_html(&[vec![
            line("Document title", 20.0),
            line("Common body size one", 10.0),
            line("Common body size two", 10.0),
            line("Common body size three", 10.0),
            previous.clone(),
            genuinely_bold,
        ]]);
        assert!(bold_html.contains("<strong>прокиевских"), "{bold_html}");
        assert!(!bold_html.contains("<p><b>прокиевских"), "{bold_html}");

        let plain_text = pages_to_text(&[page]);
        assert!(plain_text.contains(&joined), "{plain_text}");
        assert!(super::lowercase_prose_continuation(
            &previous,
            &continuation
        ));

        let mut different_size = continuation.clone();
        different_size.size = 14.0;
        assert!(!super::lowercase_prose_continuation(
            &previous,
            &different_size
        ));
        let mut different_alignment = continuation.clone();
        different_alignment.left = 60.0;
        assert!(!super::lowercase_prose_continuation(
            &previous,
            &different_alignment
        ));
        let mut different_italic_style = continuation;
        different_italic_style.runs[0].italic = true;
        assert!(!super::lowercase_prose_continuation(
            &previous,
            &different_italic_style
        ));
        let mut different_bold_style = line(
            "прокиевских европейских руководителей к Киеву. Согласно France24:",
            12.0,
        );
        different_bold_style.runs[0].bold = true;
        assert!(!super::lowercase_prose_continuation(
            &previous,
            &different_bold_style
        ));
    }

    #[test]
    fn lowercase_continuation_does_not_override_a_real_paragraph_boundary() {
        let previous = line("Завершённое предложение.", 12.0);
        let mut next = line("продолжение отдельной мысли.", 12.0);
        next.gap_before = 30.0;

        assert!(!super::lowercase_prose_continuation(&previous, &next));
        let html = lines_to_html(&[vec![previous, next]]);
        assert_eq!(
            html,
            "<p>Завершённое предложение.</p>\n<p>продолжение отдельной мысли.</p>"
        );
    }

    #[test]
    fn detects_nested_heading_levels() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Title".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 0.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Section".into(),
                    bold: true,
                    italic: false,
                }],
                size: 16.0,
                gap_before: 16.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Subsection".into(),
                    bold: true,
                    italic: false,
                }],
                size: 14.0,
                gap_before: 16.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Nested subsection".into(),
                    bold: false,
                    italic: true,
                }],
                size: 13.0,
                gap_before: 32.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Body".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 32.0,
                left: 50.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert!(html.contains("<h2><strong>Title</strong></h2>"), "{html}");
        assert!(html.contains("<h3><strong>Section</strong></h3>"), "{html}");
        assert!(html.contains("<p><b>Subsection</b></p>"), "{html}");
        assert!(super::html_to_markdown(&html).contains("**Subsection**"));
        assert!(html.contains("<p><em>Nested subsection</em></p>"), "{html}");
        assert!(!html.contains("<h1>"), "{html}");
        assert!(!html.contains("<h4>"), "{html}");
        assert!(html.ends_with("<p>Body</p>"), "{html}");
    }
}
