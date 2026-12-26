use crate::{error::AppError, services::management};
use axum::{
    Json,
    extract::{Path, Query, State},
    http::StatusCode,
    response::IntoResponse,
};
use serde::{Deserialize, Serialize};
use sqlx::SqlitePool;

pub use crate::repositories::documents::SourceDocument;
pub use crate::repositories::feeds::Feed;
pub use crate::repositories::months::Month;
pub use crate::repositories::overview::OverviewSummary;
pub use crate::repositories::review_queue::ReviewQueueDocument;
pub use crate::repositories::years::Year;

#[derive(Deserialize)]
pub struct FeedInput {
    pub display_name: String,
    #[serde(default)]
    pub description: String,
    pub refresh_interval_seconds: Option<i64>,
}

#[cfg(test)]
use crate::services::management::valid_feed_input;

#[cfg(test)]
use crate::domain::{valid_month, valid_year};

#[derive(Deserialize)]
pub struct MonthInput {
    pub source_url: String,
}

pub async fn overview_summary(
    State(pool): State<SqlitePool>,
) -> Result<Json<OverviewSummary>, StatusCode> {
    crate::repositories::overview::summary(&pool)
        .await
        .map(Json)
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

#[derive(Deserialize, Default)]
pub struct ReviewQueueFilter {
    #[serde(default)]
    pub archived: bool,
}

pub async fn list_review_queue(
    State(pool): State<SqlitePool>,
    Query(filter): Query<ReviewQueueFilter>,
) -> Result<Json<Vec<ReviewQueueDocument>>, StatusCode> {
    crate::repositories::review_queue::list(&pool, filter.archived)
        .await
        .map(Json)
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

#[derive(Deserialize)]
pub struct PromotionOverride {
    pub override_value: Option<String>,
}

pub async fn list_documents(
    Path(month_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Json<Vec<SourceDocument>>, StatusCode> {
    crate::repositories::documents::list_by_month(&pool, &month_id)
        .await
        .map(Json)
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

pub async fn set_promotion_override(
    Path(document_id): Path<String>,
    State(pool): State<SqlitePool>,
    Json(input): Json<PromotionOverride>,
) -> Result<StatusCode, StatusCode> {
    management::set_promotion_override(&pool, &document_id, input.override_value.as_deref())
        .await
        .map(|()| StatusCode::NO_CONTENT)
        .map_err(AppError::status)
}

#[derive(Serialize)]
pub struct DiscoveryResult {
    pub discovered_pdfs: usize,
}
pub use crate::services::extraction::ExtractionResult;

#[derive(Deserialize, Default)]
pub struct ForceQuery {
    pub force: Option<bool>,
}

#[derive(Serialize)]
pub struct QueuedRefresh {
    pub job_id: String,
    pub status: &'static str,
}

pub async fn force_feed_refresh(
    Path(feed_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<(StatusCode, Json<QueuedRefresh>), StatusCode> {
    management::force_feed_refresh(&pool, &feed_id)
        .await
        .map(|queued| (StatusCode::ACCEPTED, Json(queued)))
        .map_err(AppError::status)
}

pub async fn force_year_refresh(
    Path((feed_id, year)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> Result<(StatusCode, Json<QueuedRefresh>), StatusCode> {
    management::force_year_refresh(&pool, &feed_id, year)
        .await
        .map(|queued| (StatusCode::ACCEPTED, Json(queued)))
        .map_err(AppError::status)
}

pub async fn force_month_refresh(
    Path(month_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<(StatusCode, Json<QueuedRefresh>), StatusCode> {
    management::force_month_refresh(&pool, &month_id)
        .await
        .map(|queued| (StatusCode::ACCEPTED, Json(queued)))
        .map_err(AppError::status)
}

pub async fn extract_document(
    Path(document_id): Path<String>,
    State(pool): State<SqlitePool>,
    Query(query): Query<ForceQuery>,
) -> Result<Json<ExtractionResult>, StatusCode> {
    crate::services::extraction::extract_document(
        &pool,
        &document_id,
        query.force.unwrap_or(false),
        &crate::config::AppConfig::runtime(),
    )
    .await
    .map(Json)
    .map_err(crate::error::AppError::status)
}

pub async fn discover_month(
    Path(month_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Json<DiscoveryResult>, StatusCode> {
    management::discover_month(&pool, &month_id)
        .await
        .map(Json)
        .map_err(AppError::status)
}

pub async fn create_year(
    Path(feed_id): Path<String>,
    State(pool): State<SqlitePool>,
    Json(input): Json<YearInput>,
) -> Result<(StatusCode, Json<Year>), StatusCode> {
    management::create_year(&pool, feed_id, input.year)
        .await
        .map(|year| (StatusCode::CREATED, Json(year)))
        .map_err(AppError::status)
}

#[derive(Deserialize)]
pub struct YearInput {
    pub year: i64,
}

pub async fn create_month(
    Path((feed_id, year, month)): Path<(String, i64, i64)>,
    State(pool): State<SqlitePool>,
    Json(input): Json<MonthInput>,
) -> Result<(StatusCode, Json<Month>), StatusCode> {
    management::create_month(&pool, &feed_id, year, month, &input.source_url)
        .await
        .map(|month| (StatusCode::CREATED, Json(month)))
        .map_err(AppError::status)
}

pub async fn list_years(
    Path(feed_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Json<Vec<Year>>, StatusCode> {
    crate::repositories::years::list(&pool, &feed_id)
        .await
        .map(Json)
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

pub async fn list_months(
    Path((feed_id, year)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> Result<Json<Vec<Month>>, StatusCode> {
    crate::repositories::months::list(&pool, &feed_id, year)
        .await
        .map(Json)
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

pub async fn list(State(pool): State<SqlitePool>) -> Result<Json<Vec<Feed>>, StatusCode> {
    crate::repositories::feeds::list(&pool)
        .await
        .map(Json)
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

pub async fn create(
    State(pool): State<SqlitePool>,
    Json(input): Json<FeedInput>,
) -> Result<(StatusCode, Json<Feed>), StatusCode> {
    management::create(&pool, input)
        .await
        .map(|feed| (StatusCode::CREATED, Json(feed)))
        .map_err(AppError::status)
}

pub async fn update(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
    Json(input): Json<FeedInput>,
) -> Result<Json<Feed>, StatusCode> {
    management::update(&pool, &id, input)
        .await
        .map(Json)
        .map_err(AppError::status)
}

pub async fn deactivate(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
) -> impl IntoResponse {
    match crate::repositories::feeds::deactivate(&pool, &id).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn archive_feed(Path(id): Path<String>, State(pool): State<SqlitePool>) -> StatusCode {
    set_feed_active(&pool, &id, false).await
}

pub async fn restore_feed(Path(id): Path<String>, State(pool): State<SqlitePool>) -> StatusCode {
    set_feed_active(&pool, &id, true).await
}

async fn set_feed_active(pool: &SqlitePool, id: &str, active: bool) -> StatusCode {
    match crate::repositories::feeds::set_active(pool, id, active).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn permanently_delete_feed(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
) -> StatusCode {
    match crate::repositories::feeds::delete(&pool, &id).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn archive_year(
    Path((feed_id, year)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> StatusCode {
    set_year_active(&pool, &feed_id, year, false).await
}

pub async fn restore_year(
    Path((feed_id, year)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> StatusCode {
    set_year_active(&pool, &feed_id, year, true).await
}

async fn set_year_active(pool: &SqlitePool, feed_id: &str, year: i64, active: bool) -> StatusCode {
    match crate::repositories::years::set_active(pool, feed_id, year, active).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn permanently_delete_year(
    Path((feed_id, year)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> StatusCode {
    match crate::repositories::years::delete(&pool, &feed_id, year).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn archive_month(Path(id): Path<String>, State(pool): State<SqlitePool>) -> StatusCode {
    set_month_active(&pool, &id, false).await
}

pub async fn restore_month(Path(id): Path<String>, State(pool): State<SqlitePool>) -> StatusCode {
    set_month_active(&pool, &id, true).await
}

async fn set_month_active(pool: &SqlitePool, id: &str, active: bool) -> StatusCode {
    match crate::repositories::months::set_active(pool, id, active).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn permanently_delete_month(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
) -> StatusCode {
    match crate::repositories::months::delete(&pool, &id).await {
        Ok(true) => StatusCode::NO_CONTENT,
        Ok(false) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Read;

    #[test]
    fn feed_input_requires_a_nonblank_name_and_positive_interval() {
        let input = |display_name: &str, refresh_interval_seconds| FeedInput {
            display_name: display_name.into(),
            description: String::new(),
            refresh_interval_seconds,
        };
        assert!(valid_feed_input(&input(" Ada ", None)));
        assert!(valid_feed_input(&input("Ada", Some(1))));
        assert!(!valid_feed_input(&input(" \t\n ", None)));
        assert!(!valid_feed_input(&input("Ada", Some(0))));
        assert!(!valid_feed_input(&input("Ada", Some(-1))));
    }

    #[test]
    fn feed_input_ignores_legacy_engine_fields() {
        let legacy: FeedInput =
            serde_json::from_str(r#"{"display_name":"Ada","extraction_engine":"marker"}"#).unwrap();
        assert!(valid_feed_input(&legacy));
        assert_eq!(legacy.display_name, "Ada");
    }

    #[test]
    fn hierarchy_input_accepts_only_supported_calendar_ranges() {
        for year in [1, 2026, 9999] {
            assert!(valid_year(year));
        }
        for year in [i64::MIN, 0, 10000, i64::MAX] {
            assert!(!valid_year(year));
        }
        for month in [1, 6, 12] {
            assert!(valid_month(month));
        }
        for month in [i64::MIN, 0, 13, i64::MAX] {
            assert!(!valid_month(month));
        }
    }

    #[tokio::test]
    async fn management_lifecycle_persists_updates_and_cascades_deletions() {
        let (pool, path) = crate::test_support::database().await;
        let state = || State(pool.clone());
        let (status, Json(feed)) = create(
            state(),
            Json(FeedInput {
                display_name: "  Test feed  ".into(),
                description: "  description  ".into(),
                refresh_interval_seconds: Some(1800),
            }),
        )
        .await
        .unwrap();
        assert_eq!(status, StatusCode::CREATED);
        assert_eq!(feed.display_name, "Test feed");
        assert_eq!(feed.description, "description");
        assert!(
            serde_json::to_value(&feed)
                .unwrap()
                .get("extraction_engine")
                .is_none()
        );

        let Json(updated) = update(
            Path(feed.id.clone()),
            state(),
            Json(FeedInput {
                display_name: "Test feed renamed".into(),
                description: "description".into(),
                refresh_interval_seconds: Some(1800),
            }),
        )
        .await
        .unwrap();
        assert_eq!(updated.display_name, "Test feed renamed");

        let invalid = update(
            Path(feed.id.clone()),
            state(),
            Json(FeedInput {
                display_name: "  ".into(),
                description: String::new(),
                refresh_interval_seconds: None,
            }),
        )
        .await;
        assert_eq!(invalid.err(), Some(StatusCode::BAD_REQUEST));

        let (_, Json(year)) = create_year(
            Path(feed.id.clone()),
            state(),
            Json(YearInput { year: 2026 }),
        )
        .await
        .unwrap();
        assert_eq!(year.year, 2026);

        let (month_status, Json(month)) = create_month(
            Path((feed.id.clone(), 2026, 11)),
            state(),
            Json(MonthInput {
                source_url: "https://disk.yandex.ru/d/test-token".into(),
            }),
        )
        .await
        .unwrap();
        assert_eq!(month_status, StatusCode::CREATED);
        assert_eq!(month.provider, "yandex_disk");

        let duplicate_month = create_month(
            Path((feed.id.clone(), 2026, 11)),
            state(),
            Json(MonthInput {
                source_url: "https://disk.yandex.ru/d/test-token".into(),
            }),
        )
        .await;
        assert!(matches!(duplicate_month, Err(StatusCode::CONFLICT)));

        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES ('doc-1', ?, '/article.pdf', 'article.pdf', 'https://disk.yandex.ru/file.pdf', 'fp-1', 10)")
            .bind(&month.id).execute(&pool).await.unwrap();
        sqlx::query("INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES ('doc-1', 'fp-1', 'text', 'text', '<p>text</p>', 1)")
            .execute(&pool).await.unwrap();
        sqlx::query("INSERT INTO refresh_jobs (id, scope, feed_id, year, month_id, force, status) VALUES ('job-1', 'month', ?, 2026, ?, 0, 'queued')")
            .bind(&feed.id).bind(&month.id).execute(&pool).await.unwrap();

        assert_eq!(
            set_promotion_override(
                Path("doc-1".into()),
                state(),
                Json(PromotionOverride {
                    override_value: Some("include".into())
                }),
            )
            .await
            .unwrap(),
            StatusCode::NO_CONTENT,
        );
        let override_value: Option<String> = sqlx::query_scalar(
            "SELECT promotional_override FROM source_documents WHERE id='doc-1'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(override_value.as_deref(), Some("include"));
        assert_eq!(
            set_promotion_override(
                Path("doc-1".into()),
                state(),
                Json(PromotionOverride {
                    override_value: Some("invalid".into())
                }),
            )
            .await
            .unwrap_err(),
            StatusCode::BAD_REQUEST,
        );
        assert_eq!(
            set_promotion_override(
                Path("missing".into()),
                state(),
                Json(PromotionOverride {
                    override_value: None
                }),
            )
            .await
            .unwrap_err(),
            StatusCode::NOT_FOUND,
        );

        assert_eq!(
            archive_month(Path(month.id.clone()), state()).await,
            StatusCode::NO_CONTENT
        );
        let active: i64 = sqlx::query_scalar("SELECT active FROM feed_months WHERE id=?")
            .bind(&month.id)
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(active, 0);
        assert_eq!(
            restore_month(Path(month.id.clone()), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            archive_year(Path((feed.id.clone(), 2026)), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            restore_year(Path((feed.id.clone(), 2026)), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            archive_feed(Path(feed.id.clone()), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            restore_feed(Path(feed.id.clone()), state()).await,
            StatusCode::NO_CONTENT
        );

        assert_eq!(
            permanently_delete_month(Path(month.id), state()).await,
            StatusCode::NO_CONTENT
        );
        let documents: i64 =
            sqlx::query_scalar("SELECT COUNT(*) FROM source_documents WHERE id='doc-1'")
                .fetch_one(&pool)
                .await
                .unwrap();
        let cached: i64 =
            sqlx::query_scalar("SELECT COUNT(*) FROM cached_content WHERE document_id='doc-1'")
                .fetch_one(&pool)
                .await
                .unwrap();
        let jobs: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM refresh_jobs WHERE id='job-1'")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!((documents, cached, jobs), (0, 0, 0));
        assert_eq!(
            permanently_delete_year(Path((feed.id.clone(), 2026)), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            permanently_delete_feed(Path(feed.id.clone()), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            permanently_delete_feed(Path(feed.id), state()).await,
            StatusCode::NOT_FOUND
        );

        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn pdf_oxide_cache_reprocesses_old_engine_fingerprints_and_keeps_last_success_on_failure()
    {
        use sha2::{Digest, Sha256};

        let (pool, path) = crate::test_support::database().await;
        let fixture_root = std::env::temp_dir().join(format!(
            "kpapers-pdf-oxide-fixtures-{}",
            uuid::Uuid::new_v4()
        ));
        let folder = fixture_root.join("pdf-oxide");
        std::fs::create_dir_all(&folder).unwrap();
        let pdf = b"%PDF-malformed document".to_vec();
        std::fs::write(folder.join("article.pdf"), &pdf).unwrap();
        // SAFETY: this test is the only user of the fixture environment in the
        // unit suite; E2E sets the same variables in its own process.
        unsafe {
            std::env::set_var("E2E_FIXTURE_MODE", "true");
            std::env::set_var("E2E_FIXTURE_DIR", &fixture_root);
        }

        sqlx::query("INSERT INTO feeds (id, slug, display_name) VALUES ('feed', 'feed', 'Feed')")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('feed', 2026)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('month', 'feed', 2026, 11, 'yandex_disk', 'fixture://pdf-oxide/')")
            .execute(&pool).await.unwrap();
        let fingerprint = format!("{:x}", Sha256::digest(&pdf));
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES ('doc', 'month', 'article.pdf', 'article.pdf', 'https://fixture.invalid/pdf-oxide/article.pdf', ?, ?)")
            .bind(&fingerprint).bind(pdf.len() as i64).execute(&pool).await.unwrap();
        let old_marker_key = format!("pdf-text-v13:marker:{fingerprint}");
        let cached_html = "<p>посвоему, the teh</p>\n<p>Before image</p>\n<img src=\"data:image/jpeg;base64,AQID\" alt=\"\" width=\"3\" height=\"2\" style=\"max-width:100%;height:auto\">\n<p>After image</p>";
        sqlx::query("INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES ('doc', ?, 'Last successful content', 'Last successful content', ?, 1)")
            .bind(&old_marker_key).bind(cached_html).execute(&pool).await.unwrap();

        let extract = |force| {
            extract_document(
                Path("doc".into()),
                State(pool.clone()),
                Query(ForceQuery { force: Some(force) }),
            )
        };
        assert_eq!(extract(false).await.err(), Some(StatusCode::BAD_GATEWAY));
        let (status, text, html, cache_key): (String, String, String, String) = sqlx::query_as(
            "SELECT extraction_status, (SELECT extracted_text FROM cached_content WHERE document_id='doc'), (SELECT sanitized_html FROM cached_content WHERE document_id='doc'), (SELECT content_fingerprint FROM cached_content WHERE document_id='doc') FROM source_documents WHERE id='doc'",
        ).fetch_one(&pool).await.unwrap();
        assert_eq!(status, "failure");
        assert_eq!(text, "Last successful content");
        assert_eq!(
            html, cached_html,
            "the last successful inline image HTML must be retained"
        );
        assert_eq!(
            cache_key, old_marker_key,
            "Marker output must not be reused as a pdf_oxide cache match"
        );

        let old_pdfium_key = format!("pdf-text-v13:pdfium:{fingerprint}");
        sqlx::query("UPDATE cached_content SET content_fingerprint=? WHERE document_id='doc'")
            .bind(&old_pdfium_key)
            .execute(&pool)
            .await
            .unwrap();
        assert_eq!(extract(false).await.err(), Some(StatusCode::BAD_GATEWAY));
        let (text, cache_key): (String, String) = sqlx::query_as(
            "SELECT extracted_text, content_fingerprint FROM cached_content WHERE document_id='doc'",
        ).fetch_one(&pool).await.unwrap();
        assert_eq!(text, "Last successful content");
        assert_eq!(
            cache_key, old_pdfium_key,
            "Pdfium output must not be reused as a pdf_oxide cache match"
        );

        let previous_revision_key = format!("pdf-text-v15:pdf_oxide:{fingerprint}");
        sqlx::query("UPDATE cached_content SET content_fingerprint=? WHERE document_id='doc'")
            .bind(&previous_revision_key)
            .execute(&pool)
            .await
            .unwrap();
        assert_eq!(extract(false).await.err(), Some(StatusCode::BAD_GATEWAY));
        let (text, cache_key): (String, String) = sqlx::query_as(
            "SELECT extracted_text, content_fingerprint FROM cached_content WHERE document_id='doc'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(text, "Last successful content");
        assert_eq!(
            cache_key, previous_revision_key,
            "An older extraction revision must not be reused as a current cache match"
        );

        let pdf_oxide_key = crate::pdf_processing::cache_fingerprint(&fingerprint);
        sqlx::query("UPDATE cached_content SET content_fingerprint=? WHERE document_id='doc'")
            .bind(&pdf_oxide_key)
            .execute(&pool)
            .await
            .unwrap();
        assert_eq!(extract(false).await.unwrap().0.status, "cached");
        let (status, last_error): (String, Option<String>) = sqlx::query_as(
            "SELECT extraction_status, last_error FROM source_documents WHERE id='doc'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(status, "success");
        assert_eq!(last_error, None);

        sqlx::query(
            "UPDATE source_documents SET filename='2026-12-04 [skladchik.org].pdf' WHERE id='doc'",
        )
        .execute(&pool)
        .await
        .unwrap();
        let rss = crate::rss::render(Path("feed".into()), State(pool.clone())).await;
        let rss_body = axum::body::to_bytes(rss.into_body(), 1024 * 1024)
            .await
            .unwrap();
        let rss_body = String::from_utf8_lossy(&rss_body);
        assert!(rss_body.contains("<item><title>2026-12-04</title>"));
        assert!(!rss_body.contains("2026-12-04 [skladchik.org]"));
        let normalized_cached_html = crate::pdf_processing::normalize_article_heading_html(
            cached_html,
            "2026-12-04 [skladchik.org].pdf",
        );
        assert!(rss_body.contains(&format!(
            "<description><![CDATA[{normalized_cached_html}]]></description>"
        )));
        assert!(rss_body.contains(&format!(
            "<content:encoded><![CDATA[{normalized_cached_html}]]></content:encoded>"
        )));
        assert!(rss_body.contains("посвоему, the teh"));
        assert!(!rss_body.contains("[исправлено:"));
        assert!(!rss_body.contains("[corrected from:"));
        assert!(rss_body.find("Before image").unwrap() < rss_body.find("AQID").unwrap());
        assert!(rss_body.find("AQID").unwrap() < rss_body.find("After image").unwrap());
        sqlx::query("UPDATE source_documents SET filename='article.pdf' WHERE id='doc'")
            .execute(&pool)
            .await
            .unwrap();

        let refreshed_pdf =
            include_bytes!("../tests/fixtures/pdf-image-extraction/2026-11-19-crimean-bridge.pdf")
                .to_vec();
        std::fs::write(folder.join("article.pdf"), &refreshed_pdf).unwrap();
        let refreshed_fingerprint = format!("{:x}", Sha256::digest(&refreshed_pdf));
        let stale_corrected_html =
            "<p>по-своему [исправлено: посвоему]</p><p>success [corrected from: sucess]</p>";
        let stale_revision_key = format!("pdf-text-v49:pdf_oxide:{refreshed_fingerprint}");
        sqlx::query(
            "UPDATE source_documents SET content_fingerprint=?, size_bytes=? WHERE id='doc'",
        )
        .bind(&refreshed_fingerprint)
        .bind(refreshed_pdf.len() as i64)
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query("UPDATE cached_content SET content_fingerprint=?, extracted_text=?, first_page_text=?, sanitized_html=? WHERE document_id='doc'")
            .bind(&stale_revision_key)
            .bind("по-своему [исправлено: посвоему] success [corrected from: sucess]")
            .bind("по-своему [исправлено: посвоему]")
            .bind(stale_corrected_html)
            .execute(&pool)
            .await
            .unwrap();

        let refreshed = extract(false).await.unwrap();
        assert_eq!(refreshed.0.status, "success");
        let (text, html, cache_key): (String, String, String) = sqlx::query_as(
            "SELECT extracted_text, sanitized_html, content_fingerprint FROM cached_content WHERE document_id='doc'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_ne!(cache_key, stale_revision_key);
        assert!(cache_key.starts_with("pdf-text-v55:pdf_oxide:"));
        assert_ne!(
            text,
            "по-своему [исправлено: посвоему] success [corrected from: sucess]"
        );
        assert!(!text.contains("[исправлено:"));
        assert!(!text.contains("[corrected from:"));
        assert!(!html.contains("[исправлено:"));
        assert!(!html.contains("[corrected from:"));

        let reference_pdf = include_bytes!(
            "../tests/fixtures/pdf-bold-formatting/dark-enlighteners-feudalism-again.pdf"
        );
        std::fs::write(folder.join("article.pdf"), reference_pdf).unwrap();
        let reference_fingerprint = format!("{:x}", Sha256::digest(reference_pdf));
        let reference_filename =
            "20250310 - Тёмные Просветители требуют Сделать Россию Феодальной Снова.pdf";
        sqlx::query("UPDATE source_documents SET filename=?, content_fingerprint=?, size_bytes=? WHERE id='doc'")
            .bind(reference_filename)
            .bind(&reference_fingerprint)
            .bind(reference_pdf.len() as i64)
            .execute(&pool)
            .await
            .unwrap();
        let stale_reference_key = format!("pdf-text-v37:pdf_oxide:{reference_fingerprint}");
        sqlx::query("UPDATE cached_content SET content_fingerprint=?, extracted_text='stale extraction', first_page_text='stale extraction', sanitized_html='<p>stale extraction</p>' WHERE document_id='doc'")
            .bind(&stale_reference_key)
            .execute(&pool)
            .await
            .unwrap();

        let forced = extract(true).await.unwrap();
        assert_eq!(forced.0.status, "success");
        let (reference_text, reference_html, cache_key): (String, String, String) = sqlx::query_as(
            "SELECT extracted_text, sanitized_html, content_fingerprint FROM cached_content WHERE document_id='doc'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        let page_two_bold = "В случае мискастинга фильм проваливается в прокате, а история заканчивается не новой эпохой, а пробуксовыванием или фейлом. Или вообще коллапсом";
        let normal_text = "Сегодня для нас нет ничего актуальней философий.";
        assert!(cache_key.starts_with("pdf-text-v55:pdf_oxide:"));
        assert!(reference_text.contains(page_two_bold));
        assert!(reference_html.contains(&format!("<strong>{page_two_bold}</strong>")));
        assert!(reference_html.contains(normal_text));
        assert!(!reference_html.contains(&format!("<strong>{normal_text}</strong>")));
        assert_eq!(
            reference_html.matches("<h2>").count(),
            1,
            "the March 10 article must have exactly one H2 title"
        );
        assert!(!reference_html.contains("<h1>"));
        assert!(!reference_html.contains("<h4>"));
        let mut previous_level = 1;
        let mut expected_headings = Vec::new();
        let mut cursor = 0;
        while let Some((start, end, level)) = (1..=3)
            .filter_map(|level| {
                let open = format!("<h{level}>");
                reference_html[cursor..]
                    .find(&open)
                    .map(|relative| (cursor + relative, open, level))
            })
            .min_by_key(|(start, _, _)| *start)
            .and_then(|(start, open, level)| {
                let content_start = start + open.len();
                let close = format!("</h{level}>");
                reference_html[content_start..]
                    .find(&close)
                    .map(|relative_end| (start, content_start + relative_end + close.len(), level))
            })
        {
            assert!(
                level <= previous_level + 1,
                "heading hierarchy skips a level"
            );
            previous_level = level;
            let open_end = reference_html[start..].find('>').unwrap() + start + 1;
            let close_start = end - format!("</h{level}>").len();
            let heading_html = &reference_html[open_end..close_start];
            expected_headings.push((
                level,
                crate::pdf_processing::html_to_markdown(&format!(
                    "<h{level}>{heading_html}</h{level}>"
                ))
                .trim_start_matches('#')
                .trim()
                .to_owned(),
            ));
            cursor = end;
        }
        assert_eq!(expected_headings.first().map(|(level, _)| *level), Some(2));

        let rss = crate::rss::render(Path("feed".into()), State(pool.clone())).await;
        let rss_body = axum::body::to_bytes(rss.into_body(), 2 * 1024 * 1024)
            .await
            .unwrap();
        let rss_body = String::from_utf8_lossy(&rss_body);
        assert!(rss_body.contains(&format!("<strong>{page_two_bold}</strong>")));
        assert!(!rss_body.contains(&format!("<strong>{normal_text}</strong>")));
        assert!(rss_body.contains(&format!(
            "<content:encoded><![CDATA[{reference_html}]]></content:encoded>"
        )));

        let export = crate::export::export_month(Path("month".into()), State(pool.clone()))
            .await
            .unwrap();
        let export_body = axum::body::to_bytes(export.into_body(), 4 * 1024 * 1024)
            .await
            .unwrap();
        let mut archive = zip::ZipArchive::new(std::io::Cursor::new(export_body)).unwrap();
        assert_eq!(archive.len(), 1);
        let mut markdown = String::new();
        archive
            .by_index(0)
            .unwrap()
            .read_to_string(&mut markdown)
            .unwrap();
        assert!(markdown.contains(&format!("**{page_two_bold}**")));
        assert!(markdown.contains(normal_text));
        assert!(!markdown.contains(&format!("**{normal_text}**")));
        let markdown_headings = markdown
            .lines()
            .filter_map(|line| {
                let hashes = line
                    .chars()
                    .take_while(|character| *character == '#')
                    .count();
                (hashes > 0).then(|| (hashes, line[hashes..].trim().to_owned()))
            })
            .collect::<Vec<_>>();
        assert_eq!(markdown_headings, expected_headings);
        assert_eq!(
            markdown_headings
                .iter()
                .filter(|(level, _)| *level == 1)
                .count(),
            0
        );
        sqlx::query("UPDATE cached_content SET sanitized_html='<p>Body without a title heading.</p>' WHERE document_id='doc'")
            .execute(&pool)
            .await
            .unwrap();
        let fallback_rss = crate::rss::render(Path("feed".into()), State(pool.clone())).await;
        let fallback_rss = axum::body::to_bytes(fallback_rss.into_body(), 2 * 1024 * 1024)
            .await
            .unwrap();
        let fallback_rss = String::from_utf8_lossy(&fallback_rss);
        let fallback_title = reference_filename.trim_end_matches(".pdf");
        assert!(fallback_rss.contains(&format!("<h2>{fallback_title}</h2>")));
        let fallback_export =
            crate::export::export_month(Path("month".into()), State(pool.clone()))
                .await
                .unwrap();
        let fallback_export = axum::body::to_bytes(fallback_export.into_body(), 4 * 1024 * 1024)
            .await
            .unwrap();
        let mut fallback_archive =
            zip::ZipArchive::new(std::io::Cursor::new(fallback_export)).unwrap();
        let mut fallback_markdown = String::new();
        fallback_archive
            .by_index(0)
            .unwrap()
            .read_to_string(&mut fallback_markdown)
            .unwrap();
        assert!(fallback_markdown.starts_with(&format!("## {fallback_title}\n")));

        let _ = std::fs::remove_dir_all(&fixture_root);
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn overview_summary_counts_active_folders_and_documents_needing_processing() {
        let (pool, path) = crate::test_support::database().await;
        sqlx::query("INSERT INTO feeds (id, slug, display_name) VALUES ('active-feed', 'active-feed', 'Active')")
            .execute(&pool).await.unwrap();
        sqlx::query("INSERT INTO feeds (id, slug, display_name, active) VALUES ('archived-feed', 'archived-feed', 'Archived', 0)")
            .execute(&pool).await.unwrap();
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('active-feed', 2026), ('active-feed', 2025), ('archived-feed', 2026)")
            .execute(&pool).await.unwrap();
        sqlx::query("UPDATE feed_years SET active=0 WHERE feed_id='active-feed' AND year=2025")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES \
            ('active-month', 'active-feed', 2026, 1, 'yandex_disk', 'https://disk.yandex.ru/d/active'), \
            ('archived-month', 'active-feed', 2026, 2, 'yandex_disk', 'https://disk.yandex.ru/d/archived'), \
            ('archived-year-month', 'active-feed', 2025, 3, 'yandex_disk', 'https://disk.yandex.ru/d/year'), \
            ('inactive-feed-month', 'archived-feed', 2026, 4, 'yandex_disk', 'https://disk.yandex.ru/d/feed')")
            .execute(&pool).await.unwrap();
        sqlx::query("UPDATE feed_months SET active=0 WHERE id='archived-month'")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, extraction_status) VALUES \
            ('pending-doc', 'active-month', '/pending.pdf', 'pending.pdf', 'https://example.test/pending.pdf', 'pending', 10, 'pending'), \
            ('failed-doc', 'active-month', '/failed.pdf', 'failed.pdf', 'https://example.test/failed.pdf', 'failed', 10, 'failure'), \
            ('success-doc', 'active-month', '/success.pdf', 'success.pdf', 'https://example.test/success.pdf', 'success', 10, 'success'), \
            ('archived-doc', 'archived-month', '/archived.pdf', 'archived.pdf', 'https://example.test/archived.pdf', 'archived', 10, 'failure')")
            .execute(&pool).await.unwrap();
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, extraction_status) VALUES \
            ('archived-year-doc', 'archived-year-month', '/year.pdf', 'year.pdf', 'https://example.test/year.pdf', 'year', 10, 'failure'), \
            ('archived-feed-doc', 'inactive-feed-month', '/feed.pdf', 'feed.pdf', 'https://example.test/feed.pdf', 'feed', 10, 'pending')")
            .execute(&pool).await.unwrap();
        sqlx::query(
            "UPDATE source_documents SET promotional_override='include' WHERE id='failed-doc'",
        )
        .execute(&pool)
        .await
        .unwrap();

        let Json(summary) = overview_summary(State(pool.clone())).await.unwrap();
        assert_eq!(summary.source_folder_count, 1);
        assert_eq!(summary.needs_review_count, 2);

        let Json(active_queue) =
            list_review_queue(State(pool.clone()), Query(ReviewQueueFilter::default()))
                .await
                .unwrap();
        assert_eq!(
            active_queue
                .iter()
                .map(|document| document.id.as_str())
                .collect::<Vec<_>>(),
            vec!["failed-doc", "pending-doc"]
        );
        assert!(active_queue.iter().all(|document| !document.archived));
        assert_eq!(active_queue[0].feed_name, "Active");
        assert_eq!(active_queue[0].year, 2026);
        assert_eq!(active_queue[0].month, 1);
        assert_eq!(active_queue[0].month_id, "active-month");

        let Json(archived_queue) = list_review_queue(
            State(pool.clone()),
            Query(ReviewQueueFilter { archived: true }),
        )
        .await
        .unwrap();
        assert_eq!(
            archived_queue
                .iter()
                .map(|document| document.id.as_str())
                .collect::<Vec<_>>(),
            vec!["archived-doc", "archived-year-doc", "archived-feed-doc"]
        );
        assert!(archived_queue.iter().all(|document| document.archived));

        assert_eq!(
            restore_month(Path("archived-month".into()), State(pool.clone())).await,
            StatusCode::NO_CONTENT
        );
        let Json(restored_queue) =
            list_review_queue(State(pool.clone()), Query(ReviewQueueFilter::default()))
                .await
                .unwrap();
        assert!(
            restored_queue
                .iter()
                .any(|document| document.id == "archived-doc")
        );
        let Json(remaining_archived) = list_review_queue(
            State(pool.clone()),
            Query(ReviewQueueFilter { archived: true }),
        )
        .await
        .unwrap();
        assert!(
            !remaining_archived
                .iter()
                .any(|document| document.id == "archived-doc")
        );
        let Json(restored_summary) = overview_summary(State(pool.clone())).await.unwrap();
        assert_eq!(
            restored_summary.needs_review_count,
            restored_queue.len() as i64
        );
        assert_eq!(restored_summary.needs_review_count, 3);

        crate::test_support::cleanup(pool, path).await;
    }
}
