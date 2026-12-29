#![allow(clippy::expect_used, clippy::panic)]

use kpapers_api::pdf_processing::extract_pdf;

const PDF: &[u8] =
    include_bytes!("fixtures/pdf-page-continuations/reuters-imagearium-20250513.pdf");
const MAX_PDF_BYTES: usize = 25 * 1024 * 1024;
const PHRASE: &str = "поглотило вечное проклятие Востока — вечная варварская угроза";

#[test]
fn joins_full_width_uppercase_continuation_across_page_boundary() {
    let extracted = extract_pdf(PDF, MAX_PDF_BYTES).expect("fixture PDF should extract");

    assert!(
        extracted.full_text.contains(PHRASE),
        "expected joined sentence in full_text"
    );
    assert!(
        extracted
            .html
            .split("</p>")
            .any(|block| block.contains("<p>") && block.contains(PHRASE)),
        "expected joined sentence inside a single <p> in HTML"
    );
    assert!(
        !extracted.html.contains("проклятие</p>"),
        "unexpected paragraph break before Vostoka in HTML"
    );
    assert!(
        extracted
            .markdown
            .split("\n\n")
            .any(|paragraph| paragraph.contains(PHRASE)),
        "expected joined sentence in one Markdown paragraph"
    );
}
