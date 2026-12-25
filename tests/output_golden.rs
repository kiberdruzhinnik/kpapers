#![allow(
    clippy::cognitive_complexity,
    clippy::expect_used,
    clippy::panic,
    clippy::too_many_lines
)]

mod support;

use axum::{
    body::to_bytes,
    extract::{Path, State},
};
use chrono::{DateTime, Utc};
use kpapers_api::{export, rss};
use sqlx::SqlitePool;

const FIXED_NOW: &str = "2026-12-25T12:34:56Z";
const BASE_URL: &str = "https://kpapers.example/";

async fn insert_feed(pool: &SqlitePool, id: &str, name: &str, description: &str, active: bool) {
    sqlx::query(
        "INSERT INTO feeds (id, slug, display_name, description, active, refresh_interval_seconds) \
         VALUES (?, ?, ?, ?, ?, 3600)",
    )
    .bind(id)
    .bind(id)
    .bind(name)
    .bind(description)
    .bind(active)
    .execute(pool)
    .await
    .expect("insert feed");
}

async fn insert_year(pool: &SqlitePool, feed_id: &str, year: i64, active: bool) {
    sqlx::query("INSERT INTO feed_years (feed_id, year, active) VALUES (?, ?, ?)")
        .bind(feed_id)
        .bind(year)
        .bind(active)
        .execute(pool)
        .await
        .expect("insert year");
}

async fn insert_month(
    pool: &SqlitePool,
    id: &str,
    feed_id: &str,
    year: i64,
    month: i64,
    active: bool,
) {
    sqlx::query(
        "INSERT INTO feed_months (id, feed_id, year, month, provider, source_url, active) \
         VALUES (?, ?, ?, ?, 'yandex_disk', 'https://disk.yandex.ru/d/fixture', ?)",
    )
    .bind(id)
    .bind(feed_id)
    .bind(year)
    .bind(month)
    .bind(active)
    .execute(pool)
    .await
    .expect("insert month");
}

#[allow(clippy::too_many_arguments)]
async fn insert_document(
    pool: &SqlitePool,
    id: &str,
    month_id: &str,
    source_path: &str,
    filename: &str,
    publication_date: Option<&str>,
    classification: &str,
    override_value: Option<&str>,
    extraction_status: &str,
) {
    sqlx::query(
        "INSERT INTO source_documents \
         (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, \
          publication_date, promotional_classification, promotional_override, extraction_status, discovered_at) \
         VALUES (?, ?, ?, ?, ?, ?, 100, ?, ?, ?, ?, '2026-01-02 03:04:05')",
    )
    .bind(id)
    .bind(month_id)
    .bind(source_path)
    .bind(filename)
    .bind(format!("https://fixture.invalid/{source_path}"))
    .bind(format!("fingerprint-{id}"))
    .bind(publication_date)
    .bind(classification)
    .bind(override_value)
    .bind(extraction_status)
    .execute(pool)
    .await
    .expect("insert document");
}

async fn insert_cache(
    pool: &SqlitePool,
    document_id: &str,
    extracted_text: &str,
    sanitized_html: &str,
    page_count: i64,
) {
    sqlx::query(
        "INSERT INTO cached_content \
         (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) \
         VALUES (?, ?, ?, ?, ?, ?)",
    )
    .bind(document_id)
    .bind(format!("fingerprint-{document_id}"))
    .bind(extracted_text)
    .bind(extracted_text)
    .bind(sanitized_html)
    .bind(page_count)
    .execute(pool)
    .await
    .expect("insert cached content");
}

async fn seed_corpus(pool: &SqlitePool) {
    insert_feed(
        pool,
        "feed-alpha",
        "Alpha Analyst",
        "Alpha & <Friends>",
        true,
    )
    .await;
    insert_feed(pool, "feed-beta", "Beta Archive", "Inactive feed", false).await;

    insert_year(pool, "feed-alpha", 2026, true).await;
    insert_year(pool, "feed-alpha", 2025, true).await;
    insert_year(pool, "feed-alpha", 2024, false).await;
    insert_year(pool, "feed-beta", 2026, true).await;

    insert_month(pool, "m-2026-12", "feed-alpha", 2026, 12, true).await;
    insert_month(pool, "m-2026-11", "feed-alpha", 2026, 11, true).await;
    insert_month(pool, "m-2026-09", "feed-alpha", 2026, 9, false).await;
    insert_month(pool, "m-2025-12", "feed-alpha", 2025, 12, true).await;
    insert_month(pool, "m-2024-12", "feed-alpha", 2024, 12, true).await;
    insert_month(pool, "m-beta-2026-12", "feed-beta", 2026, 12, true).await;

    insert_document(
        pool,
        "doc-publish",
        "m-2026-12",
        "publish.pdf",
        "2026-12-01 Article One.pdf",
        Some("2026-12-01"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-publish",
        "First Heading\nBody one.",
        "<h1>First Heading</h1>\n<p>Body one.</p>",
        2,
    )
    .await;

    insert_document(
        pool,
        "doc-promotional",
        "m-2026-12",
        "promotional.pdf",
        "2026-12-02 Promotional Default.pdf",
        Some("2026-12-02"),
        "promotional",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-promotional",
        "Promo\nHidden.",
        "<h1>Promo</h1>\n<p>Hidden.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-include",
        "m-2026-12",
        "include.pdf",
        "2026-12-03 Promo Override Include.pdf",
        Some("2026-12-03"),
        "promotional",
        Some("include"),
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-include",
        "Included\nOverride body.",
        "<h2>Included</h2>\n<p>Override body.</p>",
        3,
    )
    .await;

    insert_document(
        pool,
        "doc-exclude",
        "m-2026-12",
        "exclude.pdf",
        "2026-12-04 Publish Override Exclude.pdf",
        Some("2026-12-04"),
        "publish",
        Some("exclude"),
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-exclude",
        "Excluded\nOverride body.",
        "<h1>Excluded</h1>\n<p>Override body.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-failure",
        "m-2026-12",
        "failure.pdf",
        "2026-12-05 Failed Extraction Cached.pdf",
        Some("2026-12-05"),
        "publish",
        None,
        "failure",
    )
    .await;
    insert_cache(
        pool,
        "doc-failure",
        "Cached Heading\nStill served in RSS.",
        "<h1>Cached Heading</h1>\n<p>Still served in RSS.</p>",
        4,
    )
    .await;

    insert_document(
        pool,
        "doc-pending",
        "m-2026-12",
        "pending.pdf",
        "2026-12-06 Pending Without Cache.pdf",
        Some("2026-12-06"),
        "publish",
        None,
        "pending",
    )
    .await;

    insert_document(
        pool,
        "doc-no-html",
        "m-2026-11",
        "no-html.pdf",
        "2026-11-10 Plain Text Only.pdf",
        Some("2026-11-10"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(pool, "doc-no-html", "Plain text\nOnly body.", "", 1).await;

    insert_document(
        pool,
        "doc-duplicate-a",
        "m-2026-11",
        "dup-a.pdf",
        "2026-11-11 Duplicate Name.pdf",
        Some("2026-11-11"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-duplicate-a",
        "Duplicate A\nBody A.",
        "<h1>Duplicate A</h1>\n<p>Body A.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-duplicate-b",
        "m-2026-11",
        "dup-b.pdf",
        "2026-11-11 Duplicate Name.pdf",
        Some("2026-11-11"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-duplicate-b",
        "Duplicate B\nBody B.",
        "<h1>Duplicate B</h1>\n<p>Body B.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-2025",
        "m-2025-12",
        "old.pdf",
        "2025-12-31 Previous Year.pdf",
        Some("2025-12-31"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-2025",
        "Previous Year\nOld body.",
        "<h1>Previous Year</h1>\n<p>Old body.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-archived-month",
        "m-2026-09",
        "archived-month.pdf",
        "2026-09-15 Archived Month.pdf",
        Some("2026-09-15"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-archived-month",
        "Archived Month\nHidden.",
        "<h1>Archived Month</h1>\n<p>Hidden.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-inactive-year",
        "m-2024-12",
        "inactive-year.pdf",
        "2024-12-15 Inactive Year.pdf",
        Some("2024-12-15"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-inactive-year",
        "Inactive Year\nHidden.",
        "<h1>Inactive Year</h1>\n<p>Hidden.</p>",
        1,
    )
    .await;

    insert_document(
        pool,
        "doc-beta",
        "m-beta-2026-12",
        "beta.pdf",
        "2026-12-20 Beta Document.pdf",
        Some("2026-12-20"),
        "publish",
        None,
        "success",
    )
    .await;
    insert_cache(
        pool,
        "doc-beta",
        "Beta\nHidden from alpha.",
        "<h1>Beta</h1>\n<p>Hidden from alpha.</p>",
        1,
    )
    .await;
}

async fn response_bytes(response: axum::response::Response) -> Vec<u8> {
    to_bytes(response.into_body(), 32 * 1024 * 1024)
        .await
        .expect("read response body")
        .to_vec()
}

#[tokio::test]
async fn rss_and_export_goldens_match_fixed_corpus() {
    let (pool, path) = support::database().await;
    seed_corpus(&pool).await;

    let now = DateTime::parse_from_rfc3339(FIXED_NOW)
        .expect("fixed clock parses")
        .with_timezone(&Utc);
    let rss_xml = rss::render_at(&pool, "feed-alpha", BASE_URL, now)
        .await
        .expect("RSS renders");
    support::assert_golden("output/rss/feed-alpha.xml", rss_xml);

    let feed_zip = export::export_feed(Path("feed-alpha".into()), State(pool.clone()))
        .await
        .expect("feed export succeeds");
    let feed_zip = response_bytes(feed_zip).await;
    support::assert_golden("output/export/feed-alpha.zip", &feed_zip);

    let year_zip = export::export_year(Path(("feed-alpha".into(), 2026)), State(pool.clone()))
        .await
        .expect("year export succeeds");
    let year_zip = response_bytes(year_zip).await;
    support::assert_golden("output/export/feed-alpha-2026.zip", &year_zip);

    let month_zip = export::export_month(Path("m-2026-12".into()), State(pool.clone()))
        .await
        .expect("month export succeeds");
    let month_zip = response_bytes(month_zip).await;
    support::assert_golden("output/export/feed-alpha-2026-12.zip", &month_zip);

    let repeated = export::export_month(Path("m-2026-12".into()), State(pool.clone()))
        .await
        .expect("repeated month export succeeds");
    assert_eq!(
        response_bytes(repeated).await,
        month_zip,
        "raw export ZIP bytes must be deterministic"
    );

    support::cleanup(pool, path).await;
}
