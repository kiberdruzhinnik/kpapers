use super::super::layout::StyledLine;
use super::has_publication_timestamp;

pub(in crate::pdf) fn strip_crimsonanalytics_preamble(page: &mut Vec<StyledLine>) {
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

#[cfg(test)]
#[allow(unused_imports)]
mod tests {
    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::extract::*;
    use crate::pdf::images::*;
    use crate::pdf::layout::*;
    use crate::pdf::render::*;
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
        repair_sponsr_title_from_filename(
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
}
