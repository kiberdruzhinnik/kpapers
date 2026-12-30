#![allow(clippy::expect_used, clippy::panic)]

use kpapers_api::pdf_processing::extract_pdf;

const MAX_PDF_BYTES: usize = 25 * 1024 * 1024;
const REFERENCE_PDF: &[u8] =
    include_bytes!("fixtures/pdf-hyphen-reconstruction/20250514-khrustalny-drakon.pdf");

#[test]
fn preserves_numeric_and_unclassified_hyphens_across_wraps_in_markdown() {
    let extracted = extract_pdf(REFERENCE_PDF, MAX_PDF_BYTES)
        .expect("reported reference PDF text should extract");

    assert!(
        extracted.markdown.contains("18-летняя"),
        "Markdown should preserve the hyphen in 18-летняя"
    );
    assert!(
        !extracted.markdown.contains("18летняя"),
        "Markdown must not merge 18- and летняя into 18летняя"
    );
    assert!(extracted.full_text.contains("18-летняя"));
    assert!(extracted.html.contains("18-летняя"));
}
