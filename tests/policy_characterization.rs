#![allow(
    clippy::cognitive_complexity,
    clippy::expect_used,
    clippy::panic,
    clippy::too_many_lines
)]

mod support;

use axum::{
    Json,
    body::to_bytes,
    extract::{Path, Query, State},
    http::StatusCode,
    response::Response,
};
use chrono::{DateTime, Utc};
use kpapers_api::{export, feed_api, rss};
use sqlx::SqlitePool;

const BASE_URL: &str = "https://kpapers.example/";
const FIXED_NOW: &str = "2026-12-25T12:34:56Z";

async fn insert_feed(pool: &SqlitePool, id: &str, name: &str, active: bool) {
    sqlx::query("INSERT INTO feeds (id, slug, display_name, active) VALUES (?, ?, ?, ?)")
        .bind(id)
        .bind(id)
        .bind(name)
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
    filename: &str,
    publication_date: &str,
    classification: &str,
    override_value: Option<&str>,
    extraction_status: &str,
    cache: bool,
) {
    sqlx::query(
        "INSERT INTO source_documents \
         (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, \
          publication_date, promotional_classification, promotional_override, extraction_status, discovered_at) \
         VALUES (?, ?, ?, ?, ?, ?, 100, ?, ?, ?, ?, '2026-01-01 00:00:00')",
    )
    .bind(id)
    .bind(month_id)
    .bind(format!("/{id}.pdf"))
    .bind(filename)
    .bind(format!("https://fixture.invalid/{id}.pdf"))
    .bind(format!("fingerprint-{id}"))
    .bind(publication_date)
    .bind(classification)
    .bind(override_value)
    .bind(extraction_status)
    .execute(pool)
    .await
    .expect("insert document");
    if cache {
        sqlx::query(
            "INSERT INTO cached_content \
             (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) \
             VALUES (?, ?, ?, ?, ?, 1)",
        )
        .bind(id)
        .bind(format!("fingerprint-{id}"))
        .bind(format!("Text for {id}"))
        .bind(format!("Text for {id}"))
        .bind(format!("<h1>{id}</h1><p>Body for {id}</p>"))
        .execute(pool)
        .await
        .expect("insert cached content");
    }
}

async fn seed_corpus() -> (SqlitePool, std::path::PathBuf) {
    let (pool, path) = support::database().await;

    insert_feed(&pool, "feed-a", "Feed A", true).await;
    insert_feed(&pool, "feed-archived", "Feed Z", false).await;

    insert_year(&pool, "feed-a", 2026, true).await;
    insert_year(&pool, "feed-a", 2025, true).await;
    insert_year(&pool, "feed-a", 2024, false).await;
    insert_year(&pool, "feed-archived", 2026, true).await;

    insert_month(&pool, "m1", "feed-a", 2026, 1, true).await;
    insert_month(&pool, "m2", "feed-a", 2026, 2, true).await;
    insert_month(&pool, "m3-arch", "feed-a", 2026, 3, false).await;
    insert_month(&pool, "m4-inactive-year", "feed-a", 2024, 1, true).await;
    insert_month(&pool, "m5-archived-feed", "feed-archived", 2026, 1, true).await;

    insert_document(
        &pool,
        "doc-ready",
        "m1",
        "2026-01-01 Ready.pdf",
        "2026-01-01",
        "publish",
        None,
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-promo",
        "m1",
        "2026-01-02 Promotional.pdf",
        "2026-01-02",
        "promotional",
        None,
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-include",
        "m1",
        "2026-01-03 Included.pdf",
        "2026-01-03",
        "promotional",
        Some("include"),
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-exclude",
        "m1",
        "2026-01-04 Excluded.pdf",
        "2026-01-04",
        "publish",
        Some("exclude"),
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-failed",
        "m1",
        "2026-01-05 Failed.pdf",
        "2026-01-05",
        "publish",
        None,
        "failure",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-pending",
        "m1",
        "2026-01-06 Pending.pdf",
        "2026-01-06",
        "publish",
        None,
        "pending",
        false,
    )
    .await;
    insert_document(
        &pool,
        "doc-second",
        "m2",
        "2026-02-01 Second.pdf",
        "2026-02-01",
        "publish",
        None,
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-second-pending",
        "m2",
        "2026-02-02 Second Pending.pdf",
        "2026-02-02",
        "publish",
        None,
        "pending",
        false,
    )
    .await;
    insert_document(
        &pool,
        "doc-arch-failure",
        "m3-arch",
        "2026-03-01 Archived Failure.pdf",
        "2026-03-01",
        "publish",
        None,
        "failure",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-arch-ready",
        "m3-arch",
        "2026-03-02 Archived Ready.pdf",
        "2026-03-02",
        "publish",
        None,
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-inactive-year",
        "m4-inactive-year",
        "2024-01-01 Inactive Year.pdf",
        "2024-01-01",
        "publish",
        None,
        "success",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-archived-feed-failure",
        "m5-archived-feed",
        "2026-01-01 Archived Feed Failure.pdf",
        "2026-01-01",
        "publish",
        None,
        "failure",
        true,
    )
    .await;
    insert_document(
        &pool,
        "doc-archived-feed-ready",
        "m5-archived-feed",
        "2026-01-02 Archived Feed Ready.pdf",
        "2026-01-02",
        "publish",
        None,
        "success",
        true,
    )
    .await;

    (pool, path)
}

fn fixed_now() -> DateTime<Utc> {
    DateTime::parse_from_rfc3339(FIXED_NOW)
        .expect("fixed clock parses")
        .with_timezone(&Utc)
}

fn rss_item_ids(xml: &str) -> Vec<String> {
    xml.split("<item>")
        .skip(1)
        .map(|item| {
            let opening = "<guid isPermaLink=\"false\">";
            let start = item.find(opening).expect("item guid start") + opening.len();
            let end = item[start..].find("</guid>").expect("item guid end") + start;
            item[start..end].to_owned()
        })
        .collect()
}

async fn render_rss(pool: &SqlitePool, feed_id: &str) -> Result<String, StatusCode> {
    rss::render_at(pool, feed_id, BASE_URL, fixed_now()).await
}

async fn rss_items(pool: &SqlitePool, feed_id: &str) -> Vec<String> {
    rss_item_ids(&render_rss(pool, feed_id).await.expect("RSS renders"))
}

async fn response_bytes(response: Response) -> Vec<u8> {
    to_bytes(response.into_body(), 16 * 1024 * 1024)
        .await
        .expect("read response body")
        .to_vec()
}

async fn zip_names(response: Response) -> Vec<String> {
    let bytes = response_bytes(response).await;
    let archive = zip::ZipArchive::new(std::io::Cursor::new(bytes)).expect("valid zip archive");
    archive
        .file_names()
        .map(|name| name.expect("zip entry name").into_owned())
        .collect()
}

async fn export_feed_names(pool: &SqlitePool, feed_id: &str) -> Result<Vec<String>, StatusCode> {
    let response = export::export_feed(Path(feed_id.to_owned()), State(pool.clone())).await?;
    Ok(zip_names(response).await)
}

async fn export_year_names(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
) -> Result<Vec<String>, StatusCode> {
    let response =
        export::export_year(Path((feed_id.to_owned(), year)), State(pool.clone())).await?;
    Ok(zip_names(response).await)
}

async fn export_month_names(pool: &SqlitePool, month_id: &str) -> Result<Vec<String>, StatusCode> {
    let response = export::export_month(Path(month_id.to_owned()), State(pool.clone())).await?;
    Ok(zip_names(response).await)
}

async fn overview_counts(pool: &SqlitePool) -> (i64, i64) {
    let summary = feed_api::overview_summary(State(pool.clone()))
        .await
        .expect("overview renders");
    (summary.source_folder_count, summary.needs_review_count)
}

async fn review_queue_ids(pool: &SqlitePool, archived: bool) -> Vec<String> {
    let documents = feed_api::list_review_queue(
        State(pool.clone()),
        Query(feed_api::ReviewQueueFilter { archived }),
    )
    .await
    .expect("review queue renders");
    documents
        .0
        .into_iter()
        .map(|document| document.id)
        .collect()
}

async fn document_ids(pool: &SqlitePool, month_id: &str) -> Vec<String> {
    let documents = feed_api::list_documents(Path(month_id.to_owned()), State(pool.clone()))
        .await
        .expect("document listing renders");
    documents
        .0
        .into_iter()
        .map(|document| document.id)
        .collect()
}

async fn set_override(
    pool: &SqlitePool,
    document_id: &str,
    value: Option<&str>,
) -> Result<StatusCode, StatusCode> {
    feed_api::set_promotion_override(
        Path(document_id.to_owned()),
        State(pool.clone()),
        Json(feed_api::PromotionOverride {
            override_value: value.map(str::to_owned),
        }),
    )
    .await
}

async fn assert_baseline(pool: &SqlitePool) {
    assert_eq!(
        rss_items(pool, "feed-a").await,
        vec!["doc-second", "doc-failed", "doc-include", "doc-ready"]
    );
    assert!(render_rss(pool, "feed-archived").await.is_err());
    assert_eq!(
        export_feed_names(pool, "feed-a")
            .await
            .expect("feed export"),
        vec![
            "Feed-A/2026/01/2026-01-01-Ready.md",
            "Feed-A/2026/01/2026-01-03-Included.md",
            "Feed-A/2026/02/2026-02-01-Second.md",
        ]
    );
    assert_eq!(overview_counts(pool).await, (2, 3));
    assert_eq!(
        review_queue_ids(pool, false).await,
        vec!["doc-failed", "doc-pending", "doc-second-pending"]
    );
    assert_eq!(
        review_queue_ids(pool, true).await,
        vec!["doc-arch-failure", "doc-archived-feed-failure"]
    );
    assert_eq!(
        document_ids(pool, "m1").await,
        vec![
            "doc-ready",
            "doc-promo",
            "doc-include",
            "doc-exclude",
            "doc-failed",
            "doc-pending",
        ]
    );
}

#[tokio::test]
async fn promotion_overrides_apply_to_rss_and_export_without_changing_review_queue() {
    let (pool, path) = seed_corpus().await;
    assert_baseline(&pool).await;

    assert_eq!(
        set_override(&pool, "doc-promo", Some("include")).await,
        Ok(StatusCode::NO_CONTENT)
    );
    assert_eq!(
        rss_items(&pool, "feed-a").await,
        vec![
            "doc-second",
            "doc-failed",
            "doc-include",
            "doc-promo",
            "doc-ready"
        ]
    );
    assert_eq!(
        export_feed_names(&pool, "feed-a")
            .await
            .expect("feed export"),
        vec![
            "Feed-A/2026/01/2026-01-01-Ready.md",
            "Feed-A/2026/01/2026-01-02-Promotional.md",
            "Feed-A/2026/01/2026-01-03-Included.md",
            "Feed-A/2026/02/2026-02-01-Second.md",
        ]
    );
    assert_eq!(
        review_queue_ids(&pool, false).await,
        vec!["doc-failed", "doc-pending", "doc-second-pending"]
    );
    let documents = feed_api::list_documents(Path("m1".to_owned()), State(pool.clone()))
        .await
        .expect("document listing renders");
    let promo = documents
        .iter()
        .find(|document| document.id == "doc-promo")
        .expect("promotional document listed");
    assert_eq!(promo.promotional_override.as_deref(), Some("include"));
    assert_eq!(
        set_override(&pool, "doc-promo", None).await,
        Ok(StatusCode::NO_CONTENT)
    );

    assert_eq!(
        set_override(&pool, "doc-ready", Some("exclude")).await,
        Ok(StatusCode::NO_CONTENT)
    );
    assert_eq!(
        rss_items(&pool, "feed-a").await,
        vec!["doc-second", "doc-failed", "doc-include"]
    );
    assert_eq!(
        export_feed_names(&pool, "feed-a")
            .await
            .expect("feed export"),
        vec![
            "Feed-A/2026/01/2026-01-03-Included.md",
            "Feed-A/2026/02/2026-02-01-Second.md",
        ]
    );
    assert_eq!(
        review_queue_ids(&pool, false).await,
        vec!["doc-failed", "doc-pending", "doc-second-pending"]
    );
    assert_eq!(
        set_override(&pool, "doc-ready", None).await,
        Ok(StatusCode::NO_CONTENT)
    );

    assert_eq!(
        set_override(&pool, "doc-include", None).await,
        Ok(StatusCode::NO_CONTENT)
    );
    assert_eq!(
        rss_items(&pool, "feed-a").await,
        vec!["doc-second", "doc-failed", "doc-ready"]
    );
    assert_eq!(
        set_override(&pool, "doc-include", Some("include")).await,
        Ok(StatusCode::NO_CONTENT)
    );

    assert_eq!(
        set_override(&pool, "doc-ready", Some("automatic")).await,
        Err(StatusCode::BAD_REQUEST)
    );
    assert_eq!(
        set_override(&pool, "missing-doc", None).await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        set_override(&pool, "missing-doc", Some("automatic")).await,
        Err(StatusCode::BAD_REQUEST)
    );

    assert_baseline(&pool).await;
    support::cleanup(pool, path).await;
}

#[tokio::test]
async fn archive_and_restore_remove_scopes_from_public_surfaces_and_route_review_queue() {
    let (pool, path) = seed_corpus().await;
    assert_baseline(&pool).await;

    assert_eq!(
        feed_api::archive_month(Path("m2".to_owned()), State(pool.clone())).await,
        StatusCode::NO_CONTENT
    );
    assert_eq!(
        rss_items(&pool, "feed-a").await,
        vec!["doc-failed", "doc-include", "doc-ready"]
    );
    assert_eq!(
        export_feed_names(&pool, "feed-a")
            .await
            .expect("feed export"),
        vec![
            "Feed-A/2026/01/2026-01-01-Ready.md",
            "Feed-A/2026/01/2026-01-03-Included.md",
        ]
    );
    assert_eq!(overview_counts(&pool).await, (1, 2));
    assert_eq!(
        review_queue_ids(&pool, false).await,
        vec!["doc-failed", "doc-pending"]
    );
    assert_eq!(
        review_queue_ids(&pool, true).await,
        vec![
            "doc-second-pending",
            "doc-arch-failure",
            "doc-archived-feed-failure"
        ]
    );
    assert_eq!(
        document_ids(&pool, "m2").await,
        vec!["doc-second", "doc-second-pending"]
    );
    assert_eq!(
        feed_api::restore_month(Path("m2".to_owned()), State(pool.clone())).await,
        StatusCode::NO_CONTENT
    );
    assert_baseline(&pool).await;

    assert_eq!(
        feed_api::archive_feed(Path("feed-a".to_owned()), State(pool.clone())).await,
        StatusCode::NO_CONTENT
    );
    assert_eq!(
        render_rss(&pool, "feed-a").await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        export_feed_names(&pool, "feed-a").await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        export_year_names(&pool, "feed-a", 2026).await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        export_month_names(&pool, "m1").await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(overview_counts(&pool).await, (0, 0));
    assert!(review_queue_ids(&pool, false).await.is_empty());
    assert_eq!(
        review_queue_ids(&pool, true).await,
        vec![
            "doc-failed",
            "doc-pending",
            "doc-second-pending",
            "doc-arch-failure",
            "doc-archived-feed-failure",
        ]
    );
    assert_eq!(
        feed_api::restore_feed(Path("feed-a".to_owned()), State(pool.clone())).await,
        StatusCode::NO_CONTENT
    );
    assert_baseline(&pool).await;

    assert_eq!(
        feed_api::archive_year(Path(("feed-a".to_owned(), 2026)), State(pool.clone())).await,
        StatusCode::NO_CONTENT
    );
    assert!(rss_items(&pool, "feed-a").await.is_empty());
    assert!(
        export_feed_names(&pool, "feed-a")
            .await
            .expect("feed export")
            .is_empty()
    );
    assert_eq!(
        export_year_names(&pool, "feed-a", 2026).await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        export_month_names(&pool, "m1").await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(overview_counts(&pool).await, (0, 0));
    assert!(review_queue_ids(&pool, false).await.is_empty());
    assert_eq!(
        review_queue_ids(&pool, true).await,
        vec![
            "doc-failed",
            "doc-pending",
            "doc-second-pending",
            "doc-arch-failure",
            "doc-archived-feed-failure",
        ]
    );
    assert_eq!(
        feed_api::restore_year(Path(("feed-a".to_owned(), 2026)), State(pool.clone())).await,
        StatusCode::NO_CONTENT
    );
    assert_baseline(&pool).await;

    assert_eq!(
        feed_api::archive_feed(Path("missing".to_owned()), State(pool.clone())).await,
        StatusCode::NOT_FOUND
    );
    assert_eq!(
        feed_api::archive_month(Path("missing".to_owned()), State(pool.clone())).await,
        StatusCode::NOT_FOUND
    );
    assert_eq!(
        feed_api::restore_year(Path(("feed-a".to_owned(), 1999)), State(pool.clone())).await,
        StatusCode::NOT_FOUND
    );

    support::cleanup(pool, path).await;
}

#[tokio::test]
async fn export_scope_filters_and_document_listing_follow_stored_scope_state() {
    let (pool, path) = seed_corpus().await;

    assert_eq!(
        export_year_names(&pool, "feed-a", 2026)
            .await
            .expect("year export"),
        vec![
            "Feed-A/2026/01/2026-01-01-Ready.md",
            "Feed-A/2026/01/2026-01-03-Included.md",
            "Feed-A/2026/02/2026-02-01-Second.md",
        ]
    );
    assert!(
        export_year_names(&pool, "feed-a", 2025)
            .await
            .expect("empty year export")
            .is_empty()
    );
    assert_eq!(
        export_year_names(&pool, "feed-a", 2024).await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        export_year_names(&pool, "feed-a", 1999).await,
        Err(StatusCode::NOT_FOUND)
    );
    assert_eq!(
        export_year_names(&pool, "feed-archived", 2026).await,
        Err(StatusCode::NOT_FOUND)
    );

    assert_eq!(
        export_month_names(&pool, "m1").await.expect("month export"),
        vec![
            "Feed-A/2026/01/2026-01-01-Ready.md",
            "Feed-A/2026/01/2026-01-03-Included.md",
        ]
    );
    assert_eq!(
        export_month_names(&pool, "m2").await.expect("month export"),
        vec!["Feed-A/2026/02/2026-02-01-Second.md"]
    );
    for month_id in ["m3-arch", "m4-inactive-year", "m5-archived-feed", "missing"] {
        assert_eq!(
            export_month_names(&pool, month_id).await,
            Err(StatusCode::NOT_FOUND),
            "{month_id}"
        );
    }

    assert_eq!(
        document_ids(&pool, "m3-arch").await,
        vec!["doc-arch-failure", "doc-arch-ready"]
    );
    assert_eq!(document_ids(&pool, "m5-archived-feed").await.len(), 2);
    assert!(document_ids(&pool, "missing").await.is_empty());

    let documents = feed_api::list_documents(Path("m1".to_owned()), State(pool.clone()))
        .await
        .expect("document listing renders");
    let overrides: Vec<(&str, Option<&str>)> = documents
        .iter()
        .map(|document| {
            (
                document.id.as_str(),
                document.promotional_override.as_deref(),
            )
        })
        .collect();
    assert_eq!(
        overrides,
        vec![
            ("doc-ready", None),
            ("doc-promo", None),
            ("doc-include", Some("include")),
            ("doc-exclude", Some("exclude")),
            ("doc-failed", None),
            ("doc-pending", None),
        ]
    );

    support::cleanup(pool, path).await;
}
