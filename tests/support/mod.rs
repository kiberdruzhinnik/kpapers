//! Golden-file helpers shared by integration tests.
//!
//! Goldens live under `tests/fixtures/golden/`. Set `UPDATE_GOLDEN=1` to write
//! the current output as the new expectation; review the resulting diff in the
//! pull request before committing it.

#![allow(dead_code, clippy::expect_used, clippy::panic)]

use kpapers_api::db;
use sqlx::SqlitePool;
use std::{
    fs,
    path::{Path, PathBuf},
};

const CONTEXT_LINES: usize = 2;
const MAX_LINE_CHARS: usize = 160;

/// Create an isolated, migrated SQLite database for an integration test.
pub async fn database() -> (SqlitePool, PathBuf) {
    let path = std::env::temp_dir().join(format!("kpapers-it-{}.sqlite", uuid::Uuid::new_v4()));
    let url = format!("sqlite://{}?mode=rwc", path.display());
    let pool = db::connect_and_migrate(&url)
        .await
        .expect("create isolated test database");
    (pool, path)
}

pub async fn cleanup(pool: SqlitePool, path: PathBuf) {
    pool.close().await;
    for suffix in ["", "-wal", "-shm"] {
        let mut file = path.as_os_str().to_os_string();
        file.push(suffix);
        let _ = fs::remove_file(PathBuf::from(file));
    }
}

pub fn golden_path(name: &str) -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("tests/fixtures/golden")
        .join(name)
}

/// Compare `actual` byte-for-byte with the committed golden file `name`.
pub fn assert_golden(name: &str, actual: impl AsRef<[u8]>) {
    let path = golden_path(name);
    if std::env::var("UPDATE_GOLDEN").is_ok_and(|value| value == "1") {
        fs::create_dir_all(path.parent().expect("golden path has a parent"))
            .expect("create golden directory");
        fs::write(&path, actual.as_ref()).expect("write golden file");
        return;
    }
    if let Err(report) = check_golden(&path, actual.as_ref()) {
        panic!("{report}");
    }
}

pub fn check_golden(path: &Path, actual: &[u8]) -> Result<(), String> {
    let expected = fs::read(path).map_err(|error| {
        format!(
            "missing golden file {} ({error}); run with UPDATE_GOLDEN=1 to create it",
            path.display()
        )
    })?;
    match diff_report(&expected, actual) {
        None => Ok(()),
        Some(diff) => Err(format!(
            "golden mismatch for {}\n{diff}\nrun with UPDATE_GOLDEN=1 to accept an intentional change",
            path.display()
        )),
    }
}

/// Describe the first difference between two byte strings, or `None` if equal.
pub fn diff_report(expected: &[u8], actual: &[u8]) -> Option<String> {
    if expected == actual {
        return None;
    }
    Some(
        match (std::str::from_utf8(expected), std::str::from_utf8(actual)) {
            (Ok(expected), Ok(actual)) => line_diff(expected, actual),
            _ => byte_diff(expected, actual),
        },
    )
}

fn line_diff(expected: &str, actual: &str) -> String {
    let expected: Vec<&str> = expected.split('\n').collect();
    let actual: Vec<&str> = actual.split('\n').collect();
    let first = expected
        .iter()
        .zip(&actual)
        .position(|(left, right)| left != right)
        .unwrap_or_else(|| expected.len().min(actual.len()));
    let mut report = format!(
        "first difference at line {} (expected {} lines, actual {} lines)\n",
        first + 1,
        expected.len(),
        actual.len()
    );
    let start = first.saturating_sub(CONTEXT_LINES);
    let end = (first + CONTEXT_LINES + 1).min(expected.len().max(actual.len()));
    for index in start..end {
        match (expected.get(index), actual.get(index)) {
            (Some(left), Some(right)) if left == right => {
                report.push_str(&format!("  {:>6}  {}\n", index + 1, clip(left)));
            }
            (left, right) => {
                if let Some(left) = left {
                    report.push_str(&format!("- {:>6}  {}\n", index + 1, clip(left)));
                }
                if let Some(right) = right {
                    report.push_str(&format!("+ {:>6}  {}\n", index + 1, clip(right)));
                }
            }
        }
    }
    report
}

fn clip(line: &str) -> String {
    let mut clipped: String = line.chars().take(MAX_LINE_CHARS).collect();
    if line.chars().count() > MAX_LINE_CHARS {
        clipped.push('…');
    }
    clipped
}

fn byte_diff(expected: &[u8], actual: &[u8]) -> String {
    let offset = expected
        .iter()
        .zip(actual)
        .position(|(left, right)| left != right)
        .unwrap_or_else(|| expected.len().min(actual.len()));
    format!(
        "binary content differs at byte offset {offset} (expected {} bytes, actual {} bytes)",
        expected.len(),
        actual.len()
    )
}
