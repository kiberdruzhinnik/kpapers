use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct Feed {
    pub id: String,
    pub display_name: String,
    pub description: String,
    pub active: bool,
    pub refresh_interval_seconds: Option<i64>,
}

pub async fn list(pool: &SqlitePool) -> Result<Vec<Feed>, sqlx::Error> {
    sqlx::query_as::<_, Feed>(
        "SELECT id, display_name, description, active, refresh_interval_seconds \
         FROM feeds ORDER BY display_name",
    )
    .fetch_all(pool)
    .await
}

pub async fn get(pool: &SqlitePool, id: &str) -> Result<Option<Feed>, sqlx::Error> {
    sqlx::query_as::<_, Feed>(
        "SELECT id, display_name, description, active, refresh_interval_seconds \
         FROM feeds WHERE id = ?",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn create(
    pool: &SqlitePool,
    id: &str,
    display_name: &str,
    description: &str,
    refresh_interval_seconds: Option<i64>,
) -> Result<Feed, sqlx::Error> {
    sqlx::query(
        "INSERT INTO feeds (id, slug, display_name, description, refresh_interval_seconds) \
         VALUES (?, ?, ?, ?, ?)",
    )
    .bind(id)
    .bind(id)
    .bind(display_name)
    .bind(description)
    .bind(refresh_interval_seconds)
    .execute(pool)
    .await?;
    get(pool, id).await?.ok_or(sqlx::Error::RowNotFound)
}

pub async fn update(
    pool: &SqlitePool,
    id: &str,
    display_name: &str,
    description: &str,
    refresh_interval_seconds: Option<i64>,
) -> Result<Option<Feed>, sqlx::Error> {
    let result = sqlx::query(
        "UPDATE feeds SET display_name = ?, description = ?, refresh_interval_seconds = ?, \
         updated_at = CURRENT_TIMESTAMP WHERE id = ? AND active = 1",
    )
    .bind(display_name)
    .bind(description)
    .bind(refresh_interval_seconds)
    .bind(id)
    .execute(pool)
    .await?;
    if result.rows_affected() == 0 {
        return Ok(None);
    }
    get(pool, id)
        .await?
        .map(Some)
        .ok_or(sqlx::Error::RowNotFound)
}

pub async fn deactivate(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    let result = sqlx::query(
        "UPDATE feeds SET active = 0, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND active = 1",
    )
    .bind(id)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn set_active(pool: &SqlitePool, id: &str, active: bool) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("UPDATE feeds SET active=?, updated_at=CURRENT_TIMESTAMP WHERE id=?")
        .bind(active)
        .bind(id)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn delete(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("DELETE FROM feeds WHERE id=?")
        .bind(id)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn exists_active(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM feeds WHERE id=? AND active=1)")
        .bind(id)
        .fetch_one(pool)
        .await
}

pub async fn exists(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM feeds WHERE id=?)")
        .bind(id)
        .fetch_one(pool)
        .await
}

pub async fn active_status(pool: &SqlitePool, id: &str) -> Result<Option<bool>, sqlx::Error> {
    let active: Option<i64> = sqlx::query_scalar("SELECT active FROM feeds WHERE id=?")
        .bind(id)
        .fetch_optional(pool)
        .await?;
    Ok(active.map(|value| value != 0))
}

pub async fn active_display_name(
    pool: &SqlitePool,
    id: &str,
) -> Result<Option<String>, sqlx::Error> {
    sqlx::query_scalar("SELECT display_name FROM feeds WHERE id = ? AND active = 1")
        .bind(id)
        .fetch_optional(pool)
        .await
}

pub async fn proxy_config(
    pool: &SqlitePool,
    id: &str,
) -> Result<Option<(String, Option<String>)>, sqlx::Error> {
    sqlx::query_as("SELECT proxy_mode, proxy_url FROM feeds WHERE id=?")
        .bind(id)
        .fetch_optional(pool)
        .await
}

pub async fn set_proxy(
    pool: &SqlitePool,
    id: &str,
    mode: &str,
    proxy_url: Option<&str>,
) -> Result<bool, sqlx::Error> {
    let result = sqlx::query(
        "UPDATE feeds SET proxy_mode=?, proxy_url=?, updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(mode)
    .bind(proxy_url)
    .bind(id)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() > 0)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn feed_queries_order_filter_and_update_activity() {
        let (pool, path) = crate::test_support::database().await;
        create(&pool, "b", "Beta", "desc", Some(60)).await.unwrap();
        create(&pool, "a", "Alpha", "", None).await.unwrap();
        create(&pool, "c", "Gamma", "", None).await.unwrap();

        let feeds = list(&pool).await.unwrap();
        assert_eq!(
            feeds
                .iter()
                .map(|feed| feed.display_name.as_str())
                .collect::<Vec<_>>(),
            vec!["Alpha", "Beta", "Gamma"]
        );
        assert!(exists_active(&pool, "a").await.unwrap());
        assert!(deactivate(&pool, "a").await.unwrap());
        assert!(!deactivate(&pool, "a").await.unwrap());
        assert_eq!(active_status(&pool, "a").await.unwrap(), Some(false));
        assert!(!exists_active(&pool, "a").await.unwrap());
        assert_eq!(active_display_name(&pool, "a").await.unwrap(), None);
        assert!(set_active(&pool, "a", true).await.unwrap());
        assert_eq!(
            active_display_name(&pool, "a").await.unwrap().as_deref(),
            Some("Alpha")
        );
        assert!(
            update(&pool, "a", "Alpha 2", "new", Some(120))
                .await
                .unwrap()
                .is_some()
        );
        assert!(deactivate(&pool, "a").await.unwrap());
        assert!(
            update(&pool, "a", "Hidden", "", None)
                .await
                .unwrap()
                .is_none()
        );
        assert!(delete(&pool, "b").await.unwrap());
        assert!(!delete(&pool, "missing").await.unwrap());
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn deleting_a_feed_cascades_through_archive_hierarchy_and_content() {
        let (pool, path) = crate::test_support::database().await;
        create(&pool, "feed", "Feed", "", None).await.unwrap();
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('feed', 2026)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('month', 'feed', 2026, 1, 'yandex_disk', 'https://example.test/1')")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES ('doc', 'month', '/doc.pdf', 'doc.pdf', 'https://example.test/doc.pdf', 'fp', 1)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES ('doc', 'fp', 'text', 'page', '<p>text</p>', 1)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_searches (id, feed_id, term, year) VALUES ('search', 'feed', 'term', 2026)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO refresh_jobs (id, scope, feed_id) VALUES ('job', 'feed', 'feed')")
            .execute(&pool)
            .await
            .unwrap();

        assert!(delete(&pool, "feed").await.unwrap());

        for table in [
            "feed_years",
            "feed_months",
            "source_documents",
            "cached_content",
            "feed_searches",
            "refresh_jobs",
        ] {
            let count: i64 = sqlx::query_scalar(&format!("SELECT COUNT(*) FROM {table}"))
                .fetch_one(&pool)
                .await
                .unwrap();
            assert_eq!(count, 0, "{table} should be cascaded");
        }
        crate::test_support::cleanup(pool, path).await;
    }
}
