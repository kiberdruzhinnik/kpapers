#![allow(clippy::expect_used, clippy::panic)]

use kpapers_api::pdf_processing::extract_pdf;

fn assert_trailing_navigation_is_removed(
    bytes: &[u8],
    article_excerpt: &str,
    teaser_excerpt: &str,
    expected_inline_images: usize,
) {
    let extracted = extract_pdf(bytes, 25 * 1024 * 1024).expect("PDF should extract");
    let tail = extracted
        .full_text
        .chars()
        .rev()
        .take(600)
        .collect::<String>();
    let tail = tail.chars().rev().collect::<String>();
    for content in [
        extracted.full_text.as_str(),
        extracted.html.as_str(),
        extracted.markdown.as_str(),
    ] {
        assert!(
            content.contains(article_excerpt),
            "article excerpt {article_excerpt:?} missing; extracted tail: {tail}"
        );
        assert!(
            !content.contains("Пропуск на новостной деск"),
            "news-desk navigation remained; extracted tail: {tail}"
        );
        assert!(
            !content.contains("Все самые свежие курсы по лучшей цене"),
            "Skladchik promotion remained; extracted tail: {tail}"
        );
        assert!(
            !content.contains(teaser_excerpt),
            "teaser remained; extracted tail: {tail}"
        );
        assert!(
            !content.contains("куплено на skladchik.ORG"),
            "purchase copy remained; extracted tail: {tail}"
        );
    }
    assert_eq!(
        extracted.html.matches("<img").count(),
        expected_inline_images,
        "unexpected inline images remained after the cutoff"
    );
}

#[test]
fn removes_trailing_promotion_from_supplied_old_money_pdf() {
    assert_trailing_navigation_is_removed(
        include_bytes!("fixtures/sponsr-trailing-promotion/old-money-faq.pdf"),
        "Вне периметра сегодняшнего текста",
        "Method to their Madness",
        12,
    );
}

#[test]
fn removes_trailing_promotion_from_supplied_crimsonanalytics_pdf() {
    assert_trailing_navigation_is_removed(
        include_bytes!("fixtures/sponsr-trailing-promotion/crimsonanalytics.pdf"),
        "Теперь последний из насущных вопросов",
        "коллапс американского рынка",
        2,
    );
}
