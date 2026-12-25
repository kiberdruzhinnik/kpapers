use sqlx::{FromRow, SqlitePool};

use super::predicates::{ACTIVE_SCOPE_PREDICATE, PUBLISHABLE_PREDICATE};

#[derive(FromRow, Debug, PartialEq, Eq)]
pub struct ExportEntry {
    pub filename: String,
    pub extracted_text: String,
    pub sanitized_html: String,
    pub year: i64,
    pub month: i64,
}

#[derive(FromRow)]
pub struct RssFeed {
    pub id: String,
    pub display_name: String,
    pub description: String,
}

#[derive(FromRow)]
pub struct RssItem {
    pub id: String,
    pub filename: String,
    pub publication_date: Option<String>,
    pub provider_modified_at: Option<String>,
    pub discovered_at: String,
    pub sanitized_html: String,
}

#[derive(FromRow)]
pub struct DownloadTarget {
    pub provider: String,
    pub source_url: String,
    pub source_path: String,
    pub feed_id: String,
}

pub async fn export_entries(
    pool: &SqlitePool,
    feed_id: Option<&str>,
    year: Option<i64>,
    month_id: Option<&str>,
) -> Result<Vec<ExportEntry>, sqlx::Error> {
    let query = format!(
        "SELECT sd.filename, cc.extracted_text, cc.sanitized_html, fy.year, fm.month \
        FROM source_documents sd \
        JOIN cached_content cc ON cc.document_id = sd.id \
        JOIN feed_months fm ON fm.id = sd.month_id \
        JOIN feed_years fy ON fy.feed_id = fm.feed_id AND fy.year = fm.year \
        JOIN feeds f ON f.id = fm.feed_id \
        WHERE {ACTIVE_SCOPE_PREDICATE} \
          AND sd.extraction_status = 'success' \
          AND {PUBLISHABLE_PREDICATE} \
          AND (?1 IS NULL OR f.id = ?1) \
          AND (?2 IS NULL OR fy.year = ?2) \
          AND (?3 IS NULL OR fm.id = ?3) \
        ORDER BY f.display_name, fy.year, fm.month, sd.filename, sd.source_path"
    );
    sqlx::query_as::<_, ExportEntry>(&query)
        .bind(feed_id)
        .bind(year)
        .bind(month_id)
        .fetch_all(pool)
        .await
}

pub async fn rss_feed(pool: &SqlitePool, feed_id: &str) -> Result<Option<RssFeed>, sqlx::Error> {
    sqlx::query_as::<_, RssFeed>(
        "SELECT id, display_name, description FROM feeds WHERE id = ? AND active = 1",
    )
    .bind(feed_id)
    .fetch_optional(pool)
    .await
}

pub async fn rss_items(pool: &SqlitePool, feed_id: &str) -> Result<Vec<RssItem>, sqlx::Error> {
    let query = format!(
        "SELECT sd.id, sd.filename, sd.publication_date, sd.provider_modified_at, \
         sd.discovered_at, cc.sanitized_html FROM source_documents sd \
         JOIN feed_months fm ON fm.id=sd.month_id \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id \
         JOIN cached_content cc ON cc.document_id=sd.id \
         WHERE fm.feed_id=? AND {ACTIVE_SCOPE_PREDICATE} AND {PUBLISHABLE_PREDICATE} \
         ORDER BY COALESCE(sd.publication_date, sd.provider_modified_at, sd.discovered_at) DESC"
    );
    sqlx::query_as::<_, RssItem>(&query)
        .bind(feed_id)
        .fetch_all(pool)
        .await
}

pub async fn public_download_target(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<Option<DownloadTarget>, sqlx::Error> {
    let query = format!(
        "SELECT fm.provider, fm.source_url, sd.source_path, fm.feed_id \
         FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id \
         JOIN cached_content cc ON cc.document_id=sd.id \
         WHERE sd.id=? AND {ACTIVE_SCOPE_PREDICATE} AND {PUBLISHABLE_PREDICATE}"
    );
    sqlx::query_as::<_, DownloadTarget>(&query)
        .bind(document_id)
        .fetch_optional(pool)
        .await
}

pub async fn review_download_target(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<Option<DownloadTarget>, sqlx::Error> {
    sqlx::query_as::<_, DownloadTarget>(
        "SELECT fm.provider, fm.source_url, sd.source_path, fm.feed_id \
         FROM source_documents sd JOIN feed_months fm ON fm.id=sd.month_id WHERE sd.id=?",
    )
    .bind(document_id)
    .fetch_optional(pool)
    .await
}

#[cfg(test)]
mod tests {
    use super::*;

    async fn seed(pool: &SqlitePool) {
        crate::repositories::feeds::create(pool, "feed", "Ada Feed", "", None)
            .await
            .unwrap();
        crate::repositories::feeds::create(pool, "archived-feed", "Archived", "", None)
            .await
            .unwrap();
        for year in [2025, 2026] {
            assert!(
                crate::repositories::years::create(pool, "feed", year)
                    .await
                    .unwrap()
            );
        }
        assert!(
            crate::repositories::years::create(pool, "archived-feed", 2026)
                .await
                .unwrap()
        );
        for (id, feed, year, month) in [
            ("m1", "feed", 2026, 1),
            ("m2", "feed", 2026, 2),
            ("m3", "feed", 2025, 3),
            ("archived-month", "feed", 2026, 4),
            ("archived-feed-month", "archived-feed", 2026, 5),
        ] {
            assert!(
                crate::repositories::months::create(
                    pool,
                    id,
                    feed,
                    year,
                    month,
                    "yandex_disk",
                    "https://example.test/source",
                )
                .await
                .unwrap()
            );
        }
        crate::repositories::feeds::set_active(pool, "archived-feed", false)
            .await
            .unwrap();
        crate::repositories::months::set_active(pool, "archived-month", false)
            .await
            .unwrap();
    }

    struct DocumentSpec<'a> {
        id: &'a str,
        month_id: &'a str,
        filename: &'a str,
        classification: &'a str,
        override_value: Option<&'a str>,
        extraction_status: &'a str,
        cached: bool,
    }

    impl<'a> DocumentSpec<'a> {
        fn new(id: &'a str, month_id: &'a str, filename: &'a str, classification: &'a str) -> Self {
            Self {
                id,
                month_id,
                filename,
                classification,
                override_value: None,
                extraction_status: "success",
                cached: true,
            }
        }

        fn override_value(mut self, value: &'a str) -> Self {
            self.override_value = Some(value);
            self
        }

        fn extraction_status(mut self, status: &'a str) -> Self {
            self.extraction_status = status;
            self
        }

        fn cached(mut self, cached: bool) -> Self {
            self.cached = cached;
            self
        }
    }

    async fn insert_document(pool: &SqlitePool, doc: DocumentSpec<'_>) {
        let DocumentSpec {
            id,
            month_id,
            filename,
            classification,
            override_value,
            extraction_status,
            cached,
        } = doc;
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, publication_date, promotional_classification, promotional_override, extraction_status) VALUES (?, ?, ?, ?, 'https://example.test/source.pdf', ?, 1, ?, ?, ?, ?)")
            .bind(id)
            .bind(month_id)
            .bind(format!("/{id}.pdf"))
            .bind(filename)
            .bind(id)
            .bind(format!("2026-01-{:02}", id.len().min(28)))
            .bind(classification)
            .bind(override_value)
            .bind(extraction_status)
            .execute(pool)
            .await
            .unwrap();
        if cached {
            sqlx::query("INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES (?, ?, ?, '', '', 1)")
                .bind(id)
                .bind(id)
                .bind(format!("text for {filename}"))
                .execute(pool)
                .await
                .unwrap();
        }
    }

    async fn seed_documents(pool: &SqlitePool) {
        seed(pool).await;
        insert_document(
            pool,
            DocumentSpec::new("ready", "m1", "ready.pdf", "publish"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("included", "m1", "included.pdf", "promotional")
                .override_value("include"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("excluded", "m1", "excluded.pdf", "publish")
                .override_value("exclude"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("promotional", "m1", "promotional.pdf", "promotional"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("failed", "m1", "failed.pdf", "publish").extraction_status("failure"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("pending", "m1", "pending.pdf", "publish")
                .extraction_status("pending"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("no-cache", "m1", "no-cache.pdf", "publish").cached(false),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("other-month", "m2", "month-two.pdf", "publish"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new("other-year", "m3", "year-2025.pdf", "publish"),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new(
                "archived-month-doc",
                "archived-month",
                "archived-month.pdf",
                "publish",
            ),
        )
        .await;
        insert_document(
            pool,
            DocumentSpec::new(
                "archived-feed-doc",
                "archived-feed-month",
                "archived-feed.pdf",
                "publish",
            ),
        )
        .await;
    }

    fn filenames(entries: &[ExportEntry]) -> Vec<&str> {
        entries
            .iter()
            .map(|entry| entry.filename.as_str())
            .collect()
    }

    #[tokio::test]
    async fn export_entries_cover_each_scope_with_active_and_publishable_filters() {
        let (pool, path) = crate::test_support::database().await;
        seed_documents(&pool).await;
        let feed = export_entries(&pool, Some("feed"), None, None)
            .await
            .unwrap();
        assert_eq!(
            filenames(&feed),
            vec![
                "year-2025.pdf",
                "included.pdf",
                "ready.pdf",
                "month-two.pdf"
            ]
        );
        let year = export_entries(&pool, Some("feed"), Some(2026), None)
            .await
            .unwrap();
        assert_eq!(
            filenames(&year),
            vec!["included.pdf", "ready.pdf", "month-two.pdf"]
        );
        let month = export_entries(&pool, None, None, Some("m1")).await.unwrap();
        assert_eq!(filenames(&month), vec!["included.pdf", "ready.pdf"]);
        let empty = export_entries(&pool, Some("feed"), Some(1999), None)
            .await
            .unwrap();
        assert!(empty.is_empty());
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn rss_queries_select_only_active_publishable_items_and_order_by_date() {
        let (pool, path) = crate::test_support::database().await;
        seed_documents(&pool).await;
        assert!(rss_feed(&pool, "archived-feed").await.unwrap().is_none());
        let feed = rss_feed(&pool, "feed").await.unwrap().unwrap();
        assert_eq!(feed.display_name, "Ada Feed");
        let items = rss_items(&pool, "feed").await.unwrap();
        let ids: Vec<&str> = items.iter().map(|item| item.id.as_str()).collect();
        assert_eq!(ids.len(), 6);
        assert_eq!(
            ids,
            vec![
                "other-month",
                "other-year",
                "included",
                "pending",
                "failed",
                "ready"
            ]
        );
        assert!(!ids.contains(&"excluded"));
        assert!(!ids.contains(&"promotional"));
        assert!(!ids.contains(&"no-cache"));
        assert!(!ids.contains(&"archived-month-doc"));
        assert!(!ids.contains(&"archived-feed-doc"));
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn public_and_review_download_targets_apply_scope_and_publication_rules() {
        let (pool, path) = crate::test_support::database().await;
        seed_documents(&pool).await;
        for public_visible in ["ready", "included", "failed", "pending"] {
            assert!(
                public_download_target(&pool, public_visible)
                    .await
                    .unwrap()
                    .is_some(),
                "{public_visible}"
            );
        }
        for hidden in [
            "excluded",
            "promotional",
            "no-cache",
            "archived-month-doc",
            "archived-feed-doc",
            "missing",
        ] {
            assert!(
                public_download_target(&pool, hidden)
                    .await
                    .unwrap()
                    .is_none(),
                "{hidden}"
            );
        }
        for review_visible in [
            "excluded",
            "promotional",
            "failed",
            "pending",
            "archived-month-doc",
            "archived-feed-doc",
        ] {
            assert!(
                review_download_target(&pool, review_visible)
                    .await
                    .unwrap()
                    .is_some(),
                "{review_visible}"
            );
        }
        assert!(
            review_download_target(&pool, "missing")
                .await
                .unwrap()
                .is_none()
        );
        crate::test_support::cleanup(pool, path).await;
    }
}
