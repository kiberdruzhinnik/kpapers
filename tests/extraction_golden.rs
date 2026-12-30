#![allow(clippy::expect_used, clippy::panic)]

mod support;

use kpapers_api::services::extraction::{Output, process_pdf};
use std::{
    collections::BTreeSet,
    fs,
    path::{Path, PathBuf},
};

const MAX_PDF_BYTES: usize = 25 * 1024 * 1024;

struct Fixture {
    path: &'static str,
    filename: &'static str,
}

/// Every PDF under `tests/fixtures/`, paired with the source filename the
/// extraction pipeline receives in production for that document.
const FIXTURES: &[Fixture] = &[
    Fixture {
        path: "pdf-bold-formatting/dark-enlighteners-feudalism-again.pdf",
        filename: "20250310 - Тёмные Просветители требуют Сделать Россию Феодальной Снова.pdf",
    },
    Fixture {
        path: "pdf-hyphen-reconstruction/20250514-khrustalny-drakon.pdf",
        filename: "20250514 - Хрустальный дракон объясняет, почему СМИ вынуждены врать.pdf",
    },
    Fixture {
        path: "pdf-image-extraction/2026-11-05-russian-list.pdf",
        filename: "2026.11.05 192688 [Новостной деск] Апдейты по бумагам «Русского списка» [skladchik.org].pdf",
    },
    Fixture {
        path: "pdf-image-extraction/2026-11-19-crimean-bridge.pdf",
        filename: "2026.11.19 195811 [Новостной деск] Последствия ударов по Крымскому мосту [skladchik.org].pdf",
    },
    Fixture {
        path: "pdf-page-continuations/reuters-imagearium-20250513.pdf",
        filename: "20250513 - Изображариум доктора Рёйтерса верно служит империи амнезий.pdf",
    },
    Fixture {
        path: "pdf-page-leaks/evangelie-three-management-errors.pdf",
        filename: "evangelie-three-management-errors.pdf",
    },
    Fixture {
        path: "snmi-publication-metadata/2026-11-05-skladchik.pdf",
        filename: "2026-11-05 [skladchik.org].pdf",
    },
    Fixture {
        path: "snmi-publication-metadata/2026-12-04-skladchik.pdf",
        filename: "2026-12-04 [skladchik.org].pdf",
    },
    Fixture {
        path: "sponsr-trailing-promotion/crimsonanalytics.pdf",
        filename: "crimsonanalytics.pdf",
    },
    Fixture {
        path: "sponsr-trailing-promotion/old-money-faq.pdf",
        filename: "old-money-faq.pdf",
    },
];

fn fixture_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures")
}

fn collect_pdfs(root: &Path) -> Vec<String> {
    fn visit(root: &Path, directory: &Path, found: &mut Vec<String>) {
        let mut entries = fs::read_dir(directory)
            .expect("read fixture directory")
            .map(|entry| entry.expect("fixture entry").path())
            .collect::<Vec<_>>();
        entries.sort();
        for path in entries {
            if path.is_dir() {
                if path.file_name().is_some_and(|name| name == "golden") {
                    continue;
                }
                visit(root, &path, found);
            } else if path
                .extension()
                .is_some_and(|extension| extension.eq_ignore_ascii_case("pdf"))
            {
                found.push(
                    path.strip_prefix(root)
                        .expect("fixture path under root")
                        .to_string_lossy()
                        .replace('\\', "/"),
                );
            }
        }
    }
    let mut found = Vec::new();
    visit(root, root, &mut found);
    found.sort();
    found
}

fn golden_prefix(path: &str) -> String {
    format!("extraction/{}", path.trim_end_matches(".pdf"))
}

#[test]
fn extraction_manifest_covers_every_fixture_pdf() {
    let discovered = collect_pdfs(&fixture_root());
    let declared = FIXTURES
        .iter()
        .map(|fixture| fixture.path.to_owned())
        .collect::<BTreeSet<_>>()
        .into_iter()
        .collect::<Vec<_>>();
    assert_eq!(
        discovered, declared,
        "update FIXTURES in tests/extraction_golden.rs for every PDF under tests/fixtures/"
    );
}

#[test]
fn extraction_goldens_match_fixture_corpus() {
    let root = fixture_root();
    let mut failures = Vec::new();
    for fixture in FIXTURES {
        let bytes = fs::read(root.join(fixture.path)).expect("read fixture PDF");
        let (extracted, classification) =
            process_pdf(fixture.filename, &bytes, MAX_PDF_BYTES, Output::Publication)
                .expect("fixture PDF extracts");

        let prefix = golden_prefix(fixture.path);
        let outputs = [
            (
                format!("{prefix}/extracted.txt"),
                extracted.full_text.clone(),
            ),
            (
                format!("{prefix}/first-page.txt"),
                extracted.first_page.clone(),
            ),
            (format!("{prefix}/sanitized.html"), extracted.html),
            (format!("{prefix}/markdown.md"), extracted.markdown),
            (
                format!("{prefix}/classification.txt"),
                classification.to_owned(),
            ),
            (
                format!("{prefix}/metadata.txt"),
                format!("page_count={}\n", extracted.page_count),
            ),
        ];
        if std::env::var("UPDATE_GOLDEN").is_ok_and(|value| value == "1") {
            for (name, content) in outputs {
                support::assert_golden(&name, content);
            }
            continue;
        }
        for (name, content) in outputs {
            if let Err(report) =
                support::check_golden(&support::golden_path(&name), content.as_bytes())
            {
                failures.push(report);
            }
        }
    }
    assert!(
        failures.is_empty(),
        "extraction golden mismatches:\n{}",
        failures.join("\n")
    );
}
