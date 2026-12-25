use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

use super::predicates::{ARCHIVED_PREDICATE, NEEDS_REVIEW_PREDICATE};

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct ReviewQueueDocument {
    pub id: String,
    pub filename: String,
    pub source_url: String,
    pub promotional_classification: String,
    pub promotional_override: Option<String>,
    pub extraction_status: String,
    pub last_error: Option<String>,
    pub feed_id: String,
    pub feed_name: String,
    pub year: i64,
    pub month: i64,
    pub month_id: String,
    pub archived: bool,
}

pub async fn list(
    pool: &SqlitePool,
    archived: bool,
) -> Result<Vec<ReviewQueueDocument>, sqlx::Error> {
    let query = format!(
        "SELECT sd.id, sd.filename, sd.source_url, sd.promotional_classification, \
                sd.promotional_override, sd.extraction_status, sd.last_error, \
                f.id AS feed_id, f.display_name AS feed_name, fy.year, fm.month, \
                fm.id AS month_id, \
                {ARCHIVED_PREDICATE} AS archived \
         FROM source_documents sd \
         JOIN feed_months fm ON fm.id = sd.month_id \
         JOIN feed_years fy ON fy.feed_id = fm.feed_id AND fy.year = fm.year \
         JOIN feeds f ON f.id = fm.feed_id \
         WHERE ({NEEDS_REVIEW_PREDICATE}) \
           AND {ARCHIVED_PREDICATE} = ? \
         ORDER BY f.display_name, fy.year DESC, fm.month, sd.filename",
    );
    sqlx::query_as::<_, ReviewQueueDocument>(&query)
        .bind(archived)
        .fetch_all(pool)
        .await
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn review_queue_orders_filters_archived_and_applies_review_predicate() {
        let (pool, path) = crate::test_support::database().await;
        for (id, name) in [("feed-b", "Beta"), ("feed-a", "Alpha")] {
            crate::repositories::feeds::create(&pool, id, name, "", None)
                .await
                .unwrap();
        }
        for (feed, year, active) in [
            ("feed-b", 2026, true),
            ("feed-a", 2025, true),
            ("feed-a", 2026, true),
        ] {
            crate::repositories::years::create(&pool, feed, year)
                .await
                .unwrap();
            if !active {
                crate::repositories::years::set_active(&pool, feed, year, false)
                    .await
                    .unwrap();
            }
        }
        for (id, feed, year, month) in [
            ("b-month", "feed-b", 2026, 1),
            ("a-2025-month", "feed-a", 2025, 3),
            ("a-2026-month", "feed-a", 2026, 2),
        ] {
            crate::repositories::months::create(
                &pool,
                id,
                feed,
                year,
                month,
                "yandex_disk",
                "https://example.test/source",
            )
            .await
            .unwrap();
        }
        crate::repositories::months::set_active(&pool, "a-2026-month", false)
            .await
            .unwrap();
        for (id, month, filename, status, classification, override_value) in [
            ("b-doc", "b-month", "b.pdf", "pending", "publish", None),
            (
                "a-doc-z",
                "a-2025-month",
                "z.pdf",
                "failure",
                "publish",
                None,
            ),
            (
                "a-doc-a",
                "a-2025-month",
                "a.pdf",
                "failure",
                "promotional",
                None,
            ),
            (
                "a-doc-ok",
                "a-2025-month",
                "ok.pdf",
                "success",
                "publish",
                None,
            ),
            (
                "a-archived",
                "a-2026-month",
                "archived.pdf",
                "pending",
                "publish",
                Some("include"),
            ),
        ] {
            sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, extraction_status, promotional_classification, promotional_override) VALUES (?, ?, ?, ?, 'https://example.test/doc.pdf', 'fp', 1, ?, ?, ?)")
                .bind(id)
                .bind(month)
                .bind(format!("/{id}.pdf"))
                .bind(filename)
                .bind(status)
                .bind(classification)
                .bind(override_value)
                .execute(&pool)
                .await
                .unwrap();
        }

        let active = list(&pool, false).await.unwrap();
        assert_eq!(
            active
                .iter()
                .map(|document| document.id.as_str())
                .collect::<Vec<_>>(),
            vec!["a-doc-a", "a-doc-z", "b-doc"]
        );
        assert!(active.iter().all(|document| !document.archived));
        assert_eq!(
            active
                .iter()
                .find(|document| document.id == "b-doc")
                .unwrap()
                .feed_name,
            "Beta"
        );
        let archived = list(&pool, true).await.unwrap();
        assert_eq!(
            archived
                .iter()
                .map(|document| document.id.as_str())
                .collect::<Vec<_>>(),
            vec!["a-archived"]
        );
        assert!(archived[0].archived);
        crate::test_support::cleanup(pool, path).await;
    }
}
