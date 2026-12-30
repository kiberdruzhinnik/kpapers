use super::super::ExtractedText;
use super::super::layout::StyledLine;
use super::super::render::{
    escape_html, html_to_markdown, normalize_title_for_comparison, strip_html_tags,
};
use super::{
    has_publication_date, has_publication_date_and_duration, has_publication_timestamp,
    is_reading_duration, remove_publication_timestamp,
};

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

pub(in crate::pdf) fn sponsr_title_from_filename(filename: &str) -> Option<String> {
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

pub(in crate::pdf) fn sponsr_body_blocks<'a>(html: &'a str, title: &str) -> Vec<&'a str> {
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

pub(in crate::pdf) fn render_sponsr_body(heading: &str, blocks: &[&str]) -> String {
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

pub(in crate::pdf) fn is_bold_sponsr_section(block: &str, text: &str) -> bool {
    (block.starts_with("<h2>") || block.starts_with("<h3>"))
        && block.contains("<strong>")
        && text.trim() != "это не инвестиционные рекомендации"
        && text.chars().count() <= 100
}

pub(in crate::pdf) fn sponsr_heading_as_paragraph(block: &str) -> Option<String> {
    ["h1", "h2", "h3"].iter().find_map(|tag| {
        block
            .strip_prefix(&format!("<{tag}>"))
            .and_then(|rest| rest.strip_suffix(&format!("</{tag}>")))
            .map(|body| format!("<p>{body}</p>"))
    })
}

pub(in crate::pdf) fn is_sponsr_publication_metadata(block: &str) -> bool {
    let text = strip_html_tags(block).to_lowercase().replace('ё', "е");
    text == "sponsr"
        || text.contains("crimsonalter")
        || has_publication_timestamp(&text)
        || has_publication_date(&text)
        || is_reading_duration(&text)
        || has_publication_date_and_duration(&text)
}

pub(in crate::pdf) fn is_expanded_article_title(preview_title: &str, candidate: &str) -> bool {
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

pub(in crate::pdf) fn strip_outer_article_block(block: &str) -> &str {
    ["p", "h1", "h2", "h3", "h4", "h5", "h6"]
        .iter()
        .find_map(|tag| {
            block
                .strip_prefix(&format!("<{tag}>"))
                .and_then(|content| content.strip_suffix(&format!("</{tag}>")))
        })
        .unwrap_or(block)
}

pub(in crate::pdf) fn rebase_text_on_article_title(
    text: &str,
    title: &str,
    separator: &str,
) -> String {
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

pub(in crate::pdf) fn remove_leading_sponsr_metadata_from_text(text: &str) -> String {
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

pub(in crate::pdf) fn remove_combined_date_duration_prefix(text: &str) -> Option<String> {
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

pub(in crate::pdf) fn strip_sponsr_preamble(page: &mut Vec<StyledLine>) {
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

pub(in crate::pdf) fn strip_sponsr_branding(pages: &mut [Vec<StyledLine>]) {
    for page in pages {
        page.retain(|line| !is_sponsr_branding_line(&line.text()));
    }
}

pub(in crate::pdf) fn is_sponsr_branding_line(text: &str) -> bool {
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
    use crate::pdf::site::*;
    use crate::pdf::test_support::*;
    use base64::Engine as _;
    use pdf_oxide::extractors::{ColorSpace, ImageData, PdfImage, PixelFormat};
    use pdf_oxide::geometry::Rect;
    use pdf_oxide::layout::{FontWeight, TextChar, TextLine, Word};
    use rand::{Rng, RngCore, SeedableRng, rngs::StdRng};
    use spellbook::Dictionary;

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
                    right: 250.0,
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

    #[test]
    fn removes_sponsr_date_only_and_reading_duration_after_filename_title() {
        let filename = "[Философское] «Корпоративная скотина» — краткий учебник прикладного и финансового карьеризма _ CrimsonAlter – Analytics _ Sponsr.pdf";
        let title = "[Философское] «Корпоративная скотина» — краткий учебник прикладного и финансового карьеризма _ CrimsonAlter – Analytics _ Sponsr";
        let article = "Сразу к делу, коллеги.";
        let later_metadata_mention = "На 11 июля 2024 года анализ занял 54 минуты.";
        let mut extracted = ExtractedText {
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

        repair_sponsr_title_from_filename(filename, &mut extracted);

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
        let mut extracted = ExtractedText {
            full_text: "27 февр 11:44 58 минут Сразу к делу, коллеги.".into(),
            html: "<h1>27 февр 11:44 58 минут</h1>\n<h2>Сразу к делу, коллеги.</h2>".into(),
            markdown: String::new(),
            first_page: "27 февр 11:44 58 минут Сразу к делу, коллеги.".into(),
            page_count: 1,
        };
        repair_sponsr_title_from_filename(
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
            let mut extracted = ExtractedText {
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

            repair_sponsr_title_from_filename(filename, &mut extracted);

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
        let mut extracted = ExtractedText {
            full_text: format!("{preview}\n\n{unrelated}\n\nТекст статьи."),
            html: format!(
                "<h2><strong>{preview}</strong></h2>\n<p>{unrelated}</p>\n<p>Текст статьи.</p>"
            ),
            markdown: String::new(),
            first_page: format!("{preview}\n{unrelated}"),
            page_count: 1,
        };

        repair_sponsr_title_from_filename(filename, &mut extracted);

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
        let mut extracted = ExtractedText {
            full_text: "27 февр 11:44 58 минут body".into(),
            html: "<p>27 февр 11:44</p>\n<h1><strong>это не инвестиционные рекомендации</strong></h1>\n<h2>Сразу к делу, коллеги.</h2>\n<h2><strong>Раздел статьи</strong></h2>\n<blockquote><p>Традиционные технические предуведомления:</p></blockquote>\n<p>Обычный текст после цитаты.</p>".into(),
            markdown: String::new(),
            first_page: "27 февр 11:44 58 минут body".into(),
            page_count: 1,
        };
        repair_sponsr_title_from_filename(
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
}
