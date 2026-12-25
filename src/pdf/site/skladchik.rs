use super::super::layout::{PositionedImage, StyledLine};

pub(in crate::pdf) fn is_skladchik_promotion(text: &str) -> bool {
    let normalized = normalized_promotion_text(text);
    normalized.contains("skladchik org")
        && normalized.contains("ты еще не в клубе")
        && normalized.contains("что такое клуб складчик")
}

pub(in crate::pdf) fn is_skladchik_purchase_promotion(text: &str) -> bool {
    let normalized = normalized_promotion_text(text);
    normalized.starts_with("куплено на") && normalized.contains("skladchik org")
}

pub(in crate::pdf) fn normalized_promotion_text(text: &str) -> String {
    text.to_lowercase()
        .replace('ё', "е")
        .chars()
        .map(|ch| if ch.is_alphanumeric() { ch } else { ' ' })
        .collect::<String>()
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
}

pub(in crate::pdf) fn is_skladchik_boundary_ad(lines: &[StyledLine]) -> bool {
    let text = lines
        .iter()
        .map(StyledLine::text)
        .collect::<Vec<_>>()
        .join("\n");
    is_skladchik_promotion(&text) || is_skladchik_purchase_promotion(&text)
}

pub(in crate::pdf) fn remove_skladchik_ad_pages(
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

#[cfg(test)]
#[allow(unused_imports)]
mod tests {
    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::extract::*;
    use crate::pdf::images::*;
    use crate::pdf::layout::*;
    use crate::pdf::render::*;
    use crate::pdf::site::crimsonanalytics::*;
    use crate::pdf::site::newsdesk::*;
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
}
