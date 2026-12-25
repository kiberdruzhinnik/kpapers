use chrono::{NaiveDate, NaiveDateTime};

use super::super::ExtractedText;
use super::super::render::{html_to_markdown, strip_html_tags};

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

pub(in crate::pdf) fn is_snmi_filename(filename: &str) -> bool {
    let basename = filename.rsplit(['/', '\\']).next().unwrap_or(filename);
    let Some(date) = basename.strip_suffix(" [skladchik.org].pdf") else {
        return false;
    };
    date.len() == 10 && NaiveDate::parse_from_str(date, "%Y-%m-%d").is_ok()
}

pub(in crate::pdf) fn remove_leading_timestamp(text: &str) -> String {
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

pub(in crate::pdf) fn is_publication_timestamp(text: &str) -> bool {
    text.len() == 16
        && text.is_ascii()
        && NaiveDateTime::parse_from_str(text, "%d.%m.%Y %H:%M").is_ok()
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
    use crate::pdf::site::skladchik::*;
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
    fn removes_only_a_leading_timestamp_from_snmi_named_pdfs() {
        let filename = "2026-12-04 [skladchik.org].pdf";
        let mut extracted = ExtractedText {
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
        let mut non_snmi = ExtractedText {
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

        let mut inline = ExtractedText {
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
}
