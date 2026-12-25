#![allow(clippy::expect_used, clippy::panic)]

mod support;

use std::fs;

fn temp_golden(contents: &[u8]) -> (std::path::PathBuf, std::path::PathBuf) {
    let directory = std::env::temp_dir().join(format!("kpapers-golden-{}", uuid::Uuid::new_v4()));
    fs::create_dir_all(&directory).expect("create temp directory");
    let path = directory.join("sample.txt");
    fs::write(&path, contents).expect("write temp golden");
    (directory, path)
}

#[test]
fn identical_content_matches() {
    let (directory, path) = temp_golden(b"alpha\nbeta\n");
    assert!(support::check_golden(&path, b"alpha\nbeta\n").is_ok());
    fs::remove_dir_all(directory).expect("remove temp directory");
}

#[test]
fn changed_line_fails_with_a_readable_diff() {
    let (directory, path) = temp_golden(b"alpha\nbeta\ngamma\n");
    let report = support::check_golden(&path, b"alpha\nBETA\ngamma\n").expect_err("must mismatch");
    assert!(report.contains("golden mismatch for"), "{report}");
    assert!(report.contains("first difference at line 2"), "{report}");
    assert!(report.contains("-      2  beta"), "{report}");
    assert!(report.contains("+      2  BETA"), "{report}");
    assert!(report.contains("UPDATE_GOLDEN=1"), "{report}");
    fs::remove_dir_all(directory).expect("remove temp directory");
}

#[test]
fn appended_and_trailing_differences_are_reported() {
    let report = support::diff_report(b"one\ntwo", b"one\ntwo\nthree").expect("must differ");
    assert!(report.contains("first difference at line 3"), "{report}");
    assert!(
        report.contains("expected 2 lines, actual 3 lines"),
        "{report}"
    );
    assert!(support::diff_report(b"same", b"same").is_none());
    assert!(support::diff_report(b"same\n", b"same").is_some());
}

#[test]
fn binary_content_reports_the_first_differing_offset() {
    let report = support::diff_report(&[0xff, 0x00, 0x01], &[0xff, 0x00, 0x02]).expect("differs");
    assert!(report.contains("byte offset 2"), "{report}");
}

#[test]
fn missing_golden_explains_how_to_create_it() {
    let path = std::env::temp_dir().join(format!("kpapers-missing-{}", uuid::Uuid::new_v4()));
    let report = support::check_golden(&path, b"anything").expect_err("missing file must fail");
    assert!(report.contains("missing golden file"), "{report}");
    assert!(report.contains("UPDATE_GOLDEN=1"), "{report}");
}

#[test]
#[should_panic(expected = "golden mismatch")]
fn assert_golden_panics_on_mismatch() {
    support::assert_golden("support/self-test.txt", "this is not the committed text\n");
}

#[test]
fn assert_golden_accepts_the_committed_text() {
    support::assert_golden("support/self-test.txt", "committed golden self-test\n");
}
