#![allow(clippy::unwrap_used, clippy::expect_used, clippy::panic)]

use kpapers_api::pdf_processing::{ExtractedText, extract_pdf, remove_snmi_publication_timestamp};

struct Example {
    filename: &'static str,
    bytes: &'static [u8],
    timestamp: &'static str,
    title: &'static str,
    subtitle: &'static str,
}

#[test]
fn removes_leading_timestamps_from_supplied_snmi_pdfs() {
    let examples = [
        Example {
            filename: "2026-12-04 [skladchik.org].pdf",
            bytes: include_bytes!("fixtures/snmi-publication-metadata/2026-12-04-skladchik.pdf"),
            timestamp: "04.12.2026 12:12",
            title: "Калининградский тейк",
            subtitle: "Литва уже колеблется",
        },
        Example {
            filename: "2026-11-05 [skladchik.org].pdf",
            bytes: include_bytes!("fixtures/snmi-publication-metadata/2026-11-05-skladchik.pdf"),
            timestamp: "05.11.2026 12:12",
            title: "Поражение Трампа",
            subtitle: "Трамп и поражение",
        },
    ];

    for example in examples {
        let mut extracted = extract_pdf(example.bytes, 25 * 1024 * 1024).unwrap();
        assert!(extracted.full_text.starts_with(example.timestamp));

        remove_snmi_publication_timestamp(example.filename, &mut extracted);

        assert!(
            !extracted.full_text.contains(example.timestamp),
            "timestamp {:?} remained in parsed text: {:?}",
            example.timestamp,
            extracted.full_text.chars().take(200).collect::<String>()
        );
        assert!(!extracted.first_page.contains(example.timestamp));
        assert!(!extracted.html.contains(example.timestamp));
        assert!(!extracted.markdown.contains(example.timestamp));
        for content in [
            extracted.full_text.as_str(),
            extracted.html.as_str(),
            extracted.markdown.as_str(),
        ] {
            assert!(
                content.contains(example.title),
                "missing title in {content}"
            );
            assert!(
                content.contains(example.subtitle),
                "missing subtitle in {content}"
            );
        }
    }
}

#[test]
fn preserves_nonleading_timestamps_and_non_snmi_filenames() {
    let timestamp = "04.12.2026 12:12";
    let mut extracted = ExtractedText {
        full_text: "Article title\n\nPublished 04.12.2026 12:12".into(),
        html: "<h2>Article title</h2>\n<p>Published 04.12.2026 12:12</p>".into(),
        markdown: "## Article title\n\nPublished 04.12.2026 12:12".into(),
        first_page: "Article title\nPublished 04.12.2026 12:12".into(),
        page_count: 1,
    };

    remove_snmi_publication_timestamp("2026-12-04 [skladchik.org].pdf", &mut extracted);
    assert!(extracted.full_text.contains(timestamp));
    assert!(extracted.html.contains(timestamp));

    let mut non_snmi = ExtractedText {
        full_text: format!("{timestamp}\n\nArticle title"),
        html: format!("<h2>{timestamp}</h2>\n<p>Article title</p>"),
        markdown: format!("## {timestamp}\n\nArticle title"),
        first_page: format!("{timestamp}\nArticle title"),
        page_count: 1,
    };
    remove_snmi_publication_timestamp("other-publication.pdf", &mut non_snmi);
    assert!(non_snmi.full_text.starts_with(timestamp));
    assert!(non_snmi.html.contains(timestamp));
}
