use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

use super::predicates::{ACTIVE_SCOPE_PREDICATE, NEEDS_REVIEW_PREDICATE};

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct OverviewSummary {
    pub source_folder_count: i64,
    pub needs_review_count: i64,
}

pub async fn summary(pool: &SqlitePool) -> Result<OverviewSummary, sqlx::Error> {
    let query = format!(
        "SELECT \
            (SELECT COUNT(*) FROM feed_months fm \
             JOIN feed_years fy ON fy.feed_id = fm.feed_id AND fy.year = fm.year \
             JOIN feeds f ON f.id = fm.feed_id \
             WHERE {ACTIVE_SCOPE_PREDICATE}) AS source_folder_count, \
            (SELECT COUNT(*) FROM source_documents sd \
             JOIN feed_months fm ON fm.id = sd.month_id \
             JOIN feed_years fy ON fy.feed_id = fm.feed_id AND fy.year = fm.year \
             JOIN feeds f ON f.id = fm.feed_id \
             WHERE {ACTIVE_SCOPE_PREDICATE} \
               AND ({NEEDS_REVIEW_PREDICATE})) \
             AS needs_review_count",
    );
    sqlx::query_as::<_, OverviewSummary>(&query)
        .fetch_one(pool)
        .await
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn overview_counts_only_active_scopes_and_review_documents() {
        let (pool, path) = crate::test_support::database().await;
        crate::repositories::feeds::create(&pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        crate::repositories::years::create(&pool, "feed", 2026)
            .await
            .unwrap();
        crate::repositories::months::create(
            &pool,
            "active-month",
            "feed",
            2026,
            1,
            "yandex_disk",
            "https://example.test/1",
        )
        .await
        .unwrap();
        crate::repositories::months::create(
            &pool,
            "archived-month",
            "feed",
            2026,
            2,
            "yandex_disk",
            "https://example.test/2",
        )
        .await
        .unwrap();
        crate::repositories::months::set_active(&pool, "archived-month", false)
            .await
            .unwrap();
        for (id, month, status, classification) in [
            ("ok", "active-month", "success", "publish"),
            ("promotional", "active-month", "success", "promotional"),
            ("pending", "active-month", "pending", "publish"),
            ("failure", "active-month", "failure", "publish"),
            ("archived", "archived-month", "pending", "publish"),
        ] {
            sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, extraction_status, promotional_classification) VALUES (?, ?, ?, ?, 'https://example.test/doc.pdf', 'fp', 1, ?, ?)")
                .bind(id)
                .bind(month)
                .bind(format!("/{id}.pdf"))
                .bind(format!("{id}.pdf"))
                .bind(status)
                .bind(classification)
                .execute(&pool)
                .await
                .unwrap();
        }
        let summary = summary(&pool).await.unwrap();
        assert_eq!(summary.source_folder_count, 1);
        assert_eq!(summary.needs_review_count, 2);
        crate::test_support::cleanup(pool, path).await;
    }
}
