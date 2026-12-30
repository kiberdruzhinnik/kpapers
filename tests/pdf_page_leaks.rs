#![allow(clippy::expect_used, clippy::panic, clippy::cognitive_complexity)]

use kpapers_api::pdf_processing::extract_pdf;
use pdf_oxide::PdfDocument;

const PDF: &[u8] = include_bytes!("fixtures/pdf-page-leaks/evangelie-three-management-errors.pdf");
const MAX_PDF_BYTES: usize = 25 * 1024 * 1024;

#[test]
fn removes_misordered_final_promotion_and_page_labels() {
    let document = PdfDocument::from_bytes(PDF.to_vec()).expect("fixture PDF should open");
    let page_count = document
        .page_count()
        .expect("page count should be readable");
    let mut page_summaries = Vec::new();
    for page_index in 0..page_count {
        let lines = document
            .extract_text_lines(page_index)
            .expect("page text should be extractable");
        let text = lines
            .iter()
            .flat_map(|line| line.words.iter().map(|word| word.text.as_str()))
            .collect::<Vec<_>>()
            .join(" ");
        let image_count = document
            .extract_images(page_index)
            .expect("page images should be extractable")
            .len();
        page_summaries.push((text, image_count));
    }

    assert_eq!(page_summaries.len(), 9);
    let promotions: Vec<_> = page_summaries
        .iter()
        .filter(|(text, _)| text.contains("Этот контент") && text.contains("Что такое Клуб"))
        .collect();
    assert_eq!(promotions.len(), 1);
    assert_eq!(promotions[0].1, 2);
    assert!(
        page_summaries
            .iter()
            .any(|(text, _)| text.contains("Лично я"))
    );

    let extracted = extract_pdf(PDF, MAX_PDF_BYTES).expect("fixture PDF should extract");
    for content in [
        extracted.full_text.as_str(),
        extracted.html.as_str(),
        extracted.markdown.as_str(),
    ] {
        assert!(content.contains("Есть один скрин деловой переписки"));
        assert!(content.contains("Лично я, ув. друзья"));
        assert!(content.contains("1,48 км"));
        assert!(content.contains("20-тысячным"));
        assert!(!content.contains("skladchik.ORG"));
        assert!(!content.contains("Что такое Клуб"));
        assert!(!content.contains("Ты еще не в Клубе"));
        for page_label in 1..=8 {
            assert!(!content.contains(&format!("\n{page_label}\n")));
        }
    }
    assert_eq!(extracted.markdown.matches("<img ").count(), 1);
    assert!(!extracted.html.contains("<blockquote>"));

    for content in [&extracted.html, &extracted.markdown] {
        let section_start = content
            .find("Кто бьёт ладошкой")
            .expect("first article section should remain");
        let image_intro = content
            .find("Есть один скрин деловой переписки")
            .expect("chat illustration introduction should remain");
        let chat_image = content
            .find("<img ")
            .expect("chat illustration should remain");
        let image_following_text = content
            .find("Лично я, ув. друзья")
            .expect("article text following the chat illustration should remain");

        assert!(section_start < image_intro);
        assert!(image_intro < chat_image);
        assert!(chat_image < image_following_text);
    }
}
