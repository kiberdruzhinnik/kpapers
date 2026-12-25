pub(super) mod crimsonanalytics;
pub(super) mod newsdesk;
pub(super) mod skladchik;
pub(super) mod snmi;
pub(super) mod sponsr;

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

pub(super) fn has_publication_date(text: &str) -> bool {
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

pub(super) fn is_russian_month(month: &str) -> bool {
    [
        "янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "ноя", "дек",
    ]
    .iter()
    .any(|prefix| month.starts_with(prefix))
}

pub(super) fn is_reading_duration(text: &str) -> bool {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    parts.len() == 2
        && parts[0].parse::<u32>().is_ok()
        && matches!(
            parts[1].trim_matches(|ch: char| !ch.is_alphabetic()),
            "минута" | "минуты" | "минут" | "минуту" | "час" | "часа" | "часов"
        )
}

pub(super) fn has_publication_date_and_duration(text: &str) -> bool {
    let parts = text.split_whitespace().collect::<Vec<_>>();
    parts.len() == 5
        && has_publication_date(&parts[..3].join(" "))
        && is_reading_duration(&parts[3..].join(" "))
}

pub(super) fn has_publication_timestamp(text: &str) -> bool {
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

pub(super) fn remove_publication_timestamp(text: &str) -> String {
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
}
