use super::super::layout::{PositionedImage, StyledLine, body_text_size};
use super::is_russian_month;
use super::skladchik::normalized_promotion_text;

pub(in crate::pdf) const TRAILING_DISCLAIMER_SEARCH_PAGES: usize = 3;

pub(in crate::pdf) const INVESTMENT_DISCLAIMER_END: &str =
    "данный документ не является личной инвестиционной рекомендацией";

pub(in crate::pdf) fn strip_trailing_sponsr_navigation(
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

pub(in crate::pdf) fn is_newsdesk_endmatter_line(
    line: &StyledLine,
    article_body_size: f32,
) -> bool {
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

pub(in crate::pdf) fn is_wrapped_newsdesk_teaser_line(
    line: &StyledLine,
    article_body_size: f32,
) -> bool {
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

pub(in crate::pdf) fn is_newsdesk_publication_date(text: &str) -> bool {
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
#[allow(unused_imports)]
mod tests {
    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::extract::*;
    use crate::pdf::images::*;
    use crate::pdf::layout::*;
    use crate::pdf::render::*;
    use crate::pdf::site::crimsonanalytics::*;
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
}
