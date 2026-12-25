use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

use super::predicates::ACTIVE_SCOPE_PREDICATE;

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct SourceDocument {
    pub id: String,
    pub filename: String,
    pub source_url: String,
    pub promotional_classification: String,
    pub promotional_override: Option<String>,
    pub extraction_status: String,
    pub last_error: Option<String>,
}

#[derive(FromRow)]
pub struct ExtractionTarget {
    pub provider: String,
    pub source_url: String,
    pub source_path: String,
    pub filename: String,
    pub size_bytes: i64,
    pub content_fingerprint: String,
    pub feed_id: String,
}

pub struct DiscoveredDocument<'a> {
    pub provider_file_id: &'a str,
    pub source_path: &'a str,
    pub filename: &'a str,
    pub source_url: &'a str,
    pub content_fingerprint: &'a str,
    pub size_bytes: i64,
    pub provider_modified_at: Option<&'a str>,
}

pub async fn list_by_month(
    pool: &SqlitePool,
    month_id: &str,
) -> Result<Vec<SourceDocument>, sqlx::Error> {
    sqlx::query_as::<_, SourceDocument>(
        "SELECT id, filename, source_url, promotional_classification, promotional_override, \
         extraction_status, last_error FROM source_documents \
         WHERE month_id = ? ORDER BY filename",
    )
    .bind(month_id)
    .fetch_all(pool)
    .await
}

pub async fn set_promotion_override(
    pool: &SqlitePool,
    document_id: &str,
    override_value: Option<&str>,
) -> Result<bool, sqlx::Error> {
    let result = sqlx::query(
        "UPDATE source_documents SET promotional_override = ?, updated_at = CURRENT_TIMESTAMP \
         WHERE id = ?",
    )
    .bind(override_value)
    .bind(document_id)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn active_extraction_target(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<Option<ExtractionTarget>, sqlx::Error> {
    let query = format!(
        "SELECT fm.provider, fm.source_url, sd.source_path, sd.filename, sd.size_bytes, \
         sd.content_fingerprint, f.id AS feed_id FROM source_documents sd \
         JOIN feed_months fm ON fm.id = sd.month_id \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id \
         WHERE sd.id = ? AND {ACTIVE_SCOPE_PREDICATE}"
    );
    sqlx::query_as::<_, ExtractionTarget>(&query)
        .bind(document_id)
        .fetch_optional(pool)
        .await
}

pub async fn upsert_discovered(
    pool: &SqlitePool,
    month_id: &str,
    document: &DiscoveredDocument<'_>,
) -> Result<(), sqlx::Error> {
    let id = uuid::Uuid::new_v4().to_string();
    sqlx::query(
        "INSERT INTO source_documents (id, month_id, provider_file_id, source_path, filename, \
         source_url, content_fingerprint, size_bytes, provider_modified_at) \
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) \
         ON CONFLICT(month_id, source_path) DO UPDATE SET \
         provider_file_id=excluded.provider_file_id, filename=excluded.filename, \
         source_url=excluded.source_url, content_fingerprint=excluded.content_fingerprint, \
         size_bytes=excluded.size_bytes, provider_modified_at=excluded.provider_modified_at, \
         updated_at=CURRENT_TIMESTAMP",
    )
    .bind(id)
    .bind(month_id)
    .bind(document.provider_file_id)
    .bind(document.source_path)
    .bind(document.filename)
    .bind(document.source_url)
    .bind(document.content_fingerprint)
    .bind(document.size_bytes)
    .bind(document.provider_modified_at)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn mark_success(
    pool: &SqlitePool,
    document_id: &str,
    promotional_classification: &str,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE source_documents SET extraction_status='success', \
         promotional_classification=?, last_error=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(promotional_classification)
    .bind(document_id)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn mark_cache_restored(pool: &SqlitePool, document_id: &str) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE source_documents SET extraction_status='success', last_error=NULL, \
         updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(document_id)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn mark_failure(
    pool: &SqlitePool,
    document_id: &str,
    error: &str,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE source_documents SET extraction_status='failure', last_error=?, \
         updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(error)
    .bind(document_id)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn last_error(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<Option<String>, sqlx::Error> {
    sqlx::query_scalar("SELECT last_error FROM source_documents WHERE id=?")
        .bind(document_id)
        .fetch_one(pool)
        .await
}

#[cfg(test)]
mod tests {
    use super::*;

    async fn seed_month(pool: &SqlitePool) {
        crate::repositories::feeds::create(pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        crate::repositories::years::create(pool, "feed", 2026)
            .await
            .unwrap();
        crate::repositories::months::create(
            pool,
            "month",
            "feed",
            2026,
            1,
            "yandex_disk",
            "https://example.test/1",
        )
        .await
        .unwrap();
    }

    #[tokio::test]
    async fn documents_order_by_filename_and_update_override_and_status() {
        let (pool, path) = crate::test_support::database().await;
        seed_month(&pool).await;
        for (id, filename) in [("b", "b.pdf"), ("a", "a.pdf"), ("c", "c.pdf")] {
            sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES (?, 'month', ?, ?, 'https://example.test/doc.pdf', 'fp', 1)")
                .bind(id)
                .bind(format!("/{id}.pdf"))
                .bind(filename)
                .execute(&pool)
                .await
                .unwrap();
        }
        assert_eq!(
            list_by_month(&pool, "month")
                .await
                .unwrap()
                .iter()
                .map(|document| document.filename.as_str())
                .collect::<Vec<_>>(),
            vec!["a.pdf", "b.pdf", "c.pdf"]
        );
        assert!(
            set_promotion_override(&pool, "a", Some("include"))
                .await
                .unwrap()
        );
        assert!(
            !set_promotion_override(&pool, "missing", None)
                .await
                .unwrap()
        );
        mark_success(&pool, "a", "promotional").await.unwrap();
        mark_failure(&pool, "b", "failed detail").await.unwrap();
        mark_cache_restored(&pool, "b").await.unwrap();
        let documents = list_by_month(&pool, "month").await.unwrap();
        assert_eq!(
            documents[0].promotional_override.as_deref(),
            Some("include")
        );
        assert_eq!(documents[0].extraction_status, "success");
        assert_eq!(documents[0].promotional_classification, "promotional");
        assert_eq!(documents[1].extraction_status, "success");
        assert_eq!(documents[1].last_error, None);
        assert_eq!(last_error(&pool, "b").await.unwrap(), None);
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn upsert_discovered_updates_existing_row_without_replacing_identity() {
        let (pool, path) = crate::test_support::database().await;
        seed_month(&pool).await;
        let first = DiscoveredDocument {
            provider_file_id: "v1",
            source_path: "/article.pdf",
            filename: "old.pdf",
            source_url: "https://example.test/old.pdf",
            content_fingerprint: "fp1",
            size_bytes: 10,
            provider_modified_at: Some("2026-01-01T00:00:00Z"),
        };
        upsert_discovered(&pool, "month", &first).await.unwrap();
        let original_id: String = sqlx::query_scalar("SELECT id FROM source_documents")
            .fetch_one(&pool)
            .await
            .unwrap();
        sqlx::query("UPDATE source_documents SET extraction_status='success', promotional_override='exclude'")
            .execute(&pool)
            .await
            .unwrap();
        let second = DiscoveredDocument {
            provider_file_id: "v2",
            source_path: "/article.pdf",
            filename: "new.pdf",
            source_url: "https://example.test/new.pdf",
            content_fingerprint: "fp2",
            size_bytes: 20,
            provider_modified_at: None,
        };
        upsert_discovered(&pool, "month", &second).await.unwrap();
        let documents = list_by_month(&pool, "month").await.unwrap();
        assert_eq!(documents.len(), 1);
        assert_eq!(documents[0].id, original_id);
        assert_eq!(documents[0].filename, "new.pdf");
        assert_eq!(documents[0].source_url, "https://example.test/new.pdf");
        assert_eq!(documents[0].extraction_status, "success");
        assert_eq!(
            documents[0].promotional_override.as_deref(),
            Some("exclude")
        );
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn active_extraction_target_requires_active_scope() {
        let (pool, path) = crate::test_support::database().await;
        seed_month(&pool).await;
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES ('doc', 'month', '/doc.pdf', 'doc.pdf', 'https://example.test/doc.pdf', 'fp', 1)")
            .execute(&pool)
            .await
            .unwrap();
        let target = active_extraction_target(&pool, "doc")
            .await
            .unwrap()
            .unwrap();
        assert_eq!(target.provider, "yandex_disk");
        assert_eq!(target.feed_id, "feed");
        crate::repositories::months::set_active(&pool, "month", false)
            .await
            .unwrap();
        assert!(
            active_extraction_target(&pool, "doc")
                .await
                .unwrap()
                .is_none()
        );
        crate::test_support::cleanup(pool, path).await;
    }
}
