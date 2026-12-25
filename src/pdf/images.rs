use base64::{Engine, engine::general_purpose::STANDARD};
use image::{DynamicImage, GenericImageView, ImageEncoder, codecs::jpeg::JpegEncoder};
use pdf_oxide::PdfDocument;
use pdf_oxide::extractors::PdfImage;
use pdf_oxide::geometry::Rect;
use pdf_oxide::rendering::{ImageFormat, RenderOptions, render_page_region};

use super::layout::{PositionedImage, StyledLine};

pub(super) const MAX_PDF_IMAGE_COUNT: usize = 100;
pub(super) const MAX_PDF_IMAGE_DIMENSION: u32 = 20_000;
pub(super) const MAX_PDF_IMAGE_PIXELS: u64 = 8_000_000;
pub(super) const MAX_PDF_TOTAL_IMAGE_PIXELS: u64 = 32_000_000;
pub(super) const MAX_PDF_INLINE_IMAGE_BYTES: usize = 8 * 1024 * 1024;

#[derive(Default)]
pub(super) struct ImageBudget {
    pub(super) count: usize,
    pub(super) pixels: u64,
    pub(super) inline_bytes: usize,
}

pub(super) fn image_within_budget(width: u32, height: u32, budget: &mut ImageBudget) -> bool {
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

pub(super) fn inline_image_within_budget(html: &str, budget: &mut ImageBudget) -> bool {
    if budget.inline_bytes.saturating_add(html.len()) > MAX_PDF_INLINE_IMAGE_BYTES {
        return false;
    }
    budget.inline_bytes += html.len();
    true
}

pub(super) fn extract_pdf_page_images(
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

pub(super) fn process_pdf_page_image(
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

pub(super) fn optimized_pdf_image(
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

pub(super) fn extract_vector_page_images(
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

pub(super) fn process_vector_figure(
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

pub(super) fn check_image_dimensions(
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

pub(super) fn positioned_inline_image(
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

pub(super) fn optimize_pdf_image(image: &PdfImage) -> Result<Option<(String, u32, u32)>, String> {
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

pub(super) fn is_skladchik_banner(image: &DynamicImage) -> bool {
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

pub(super) fn optimize_decoded_image(decoded: DynamicImage) -> Result<(String, u32, u32), String> {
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

pub(super) fn extract_vector_figures(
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

pub(super) const VECTOR_RENDER_DPI: u32 = 150;
pub(super) const VECTOR_RENDER_MAX_PIXELS: u64 = 4_000_000;

pub(super) fn render_pdf_region(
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
pub(super) fn render_budget_allows_page(media: (f32, f32, f32, f32)) -> bool {
    let scale = VECTOR_RENDER_DPI as f32 / 72.0;
    let width = (media.2 - media.0) * scale;
    let height = (media.3 - media.1) * scale;
    let pixels = width.ceil() * height.ceil();
    pixels.is_finite() && (0.0..=VECTOR_RENDER_MAX_PIXELS as f32).contains(&pixels)
}

/// Converts a `(left, bottom, right, top)` crop in PDF page points into the
/// `(x, y, width, height)` rect the renderer expects, relative to the media box.
pub(super) fn crop_region_pt(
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

pub(super) fn inline_jpeg_image_html(data_uri: &str, width: u32, height: u32) -> Option<String> {
    let markup = format!(
        "<img src=\"{data_uri}\" alt=\"\" width=\"{width}\" height=\"{height}\" style=\"max-width:100%;height:auto\">"
    );
    is_safe_inline_jpeg_image_markup(&markup).then_some(markup)
}

pub(super) fn is_safe_inline_jpeg_image_markup(markup: &str) -> bool {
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

#[cfg(test)]
#[allow(unused_imports)]
mod tests {
    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::extract::*;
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
    fn crop_region_maps_to_a_media_relative_rect() {
        let media = (0.0, 0.0, 595.0, 842.0);
        assert_eq!(
            crop_region_pt(media, (10.0, 20.0, 110.0, 220.0)),
            Some((10.0, 20.0, 100.0, 200.0))
        );
    }

    #[test]
    fn crop_region_subtracts_a_shifted_media_origin() {
        let media = (18.0, 24.0, 577.0, 818.0);
        assert_eq!(
            crop_region_pt(media, (28.0, 44.0, 128.0, 244.0)),
            Some((10.0, 20.0, 100.0, 200.0))
        );
    }

    #[test]
    fn crop_region_rejects_empty_inverted_or_non_finite_rects() {
        let media = (0.0, 0.0, 595.0, 842.0);
        assert_eq!(crop_region_pt(media, (10.0, 20.0, 10.0, 220.0)), None);
        assert_eq!(crop_region_pt(media, (10.0, 220.0, 110.0, 20.0)), None);
        assert_eq!(crop_region_pt(media, (f32::NAN, 20.0, 110.0, 220.0)), None);
    }

    #[test]
    fn render_budget_rejects_oversized_and_non_finite_pages() {
        assert!(render_budget_allows_page((0.0, 0.0, 595.0, 842.0)));
        assert!(!render_budget_allows_page((0.0, 0.0, 12_608.0, 16_806.0)));
        assert!(!render_budget_allows_page((f32::NAN, 0.0, 595.0, 842.0)));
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
    fn rejects_oversized_pdf_images_before_decoding_pixel_data() {
        let image = PdfImage::new(
            MAX_PDF_IMAGE_DIMENSION + 1,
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
}
