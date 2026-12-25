use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

use super::predicates::ACTIVE_SCOPE_PREDICATE;

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct Month {
    pub id: String,
    pub feed_id: String,
    pub year: i64,
    pub month: i64,
    pub provider: String,
    pub source_url: String,
    pub active: bool,
    pub last_attempt_at: Option<String>,
    pub next_refresh_at: Option<String>,
    pub last_result: Option<String>,
    pub last_error: Option<String>,
}

#[derive(FromRow)]
pub struct DueMonth {
    pub id: String,
    pub feed_id: String,
    pub year: i64,
    pub month: i64,
    pub override_seconds: Option<i64>,
    pub next_refresh_at: Option<String>,
}

pub async fn list(pool: &SqlitePool, feed_id: &str, year: i64) -> Result<Vec<Month>, sqlx::Error> {
    sqlx::query_as::<_, Month>(
        "SELECT id, feed_id, year, month, provider, source_url, active, last_attempt_at, \
         next_refresh_at, last_result, last_error FROM feed_months \
         WHERE feed_id = ? AND year = ? ORDER BY month",
    )
    .bind(feed_id)
    .bind(year)
    .fetch_all(pool)
    .await
}

pub async fn get(pool: &SqlitePool, id: &str) -> Result<Option<Month>, sqlx::Error> {
    sqlx::query_as::<_, Month>(
        "SELECT id, feed_id, year, month, provider, source_url, active, last_attempt_at, \
         next_refresh_at, last_result, last_error FROM feed_months WHERE id = ?",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn create(
    pool: &SqlitePool,
    id: &str,
    feed_id: &str,
    year: i64,
    month: i64,
    provider: &str,
    source_url: &str,
) -> Result<bool, sqlx::Error> {
    let result = sqlx::query(
        "INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) \
         SELECT ?, y.feed_id, y.year, ?, ?, ? FROM feed_years y JOIN feeds f ON f.id=y.feed_id \
         WHERE y.feed_id = ? AND y.year = ? AND y.active=1 AND f.active=1",
    )
    .bind(id)
    .bind(month)
    .bind(provider)
    .bind(source_url)
    .bind(feed_id)
    .bind(year)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn set_active(pool: &SqlitePool, id: &str, active: bool) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("UPDATE feed_months SET active=? WHERE id=?")
        .bind(active)
        .bind(id)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn delete(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("DELETE FROM feed_months WHERE id=?")
        .bind(id)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn active_scope(
    pool: &SqlitePool,
    id: &str,
) -> Result<Option<(String, i64)>, sqlx::Error> {
    sqlx::query_as(
        "SELECT m.feed_id,m.year FROM feed_months m JOIN feeds f ON f.id=m.feed_id \
         JOIN feed_years y ON y.feed_id=m.feed_id AND y.year=m.year \
         WHERE m.id=? AND m.active=1 AND y.active=1 AND f.active=1",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn active_discovery_target(
    pool: &SqlitePool,
    id: &str,
) -> Result<Option<(String, String, String)>, sqlx::Error> {
    sqlx::query_as(
        "SELECT fm.provider, fm.source_url, fm.feed_id FROM feed_months fm \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id \
         WHERE fm.id = ? AND fm.active=1 AND fy.active=1 AND f.active=1",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn active_export_info(
    pool: &SqlitePool,
    id: &str,
) -> Result<Option<(String, i64, i64)>, sqlx::Error> {
    sqlx::query_as(
        "SELECT f.display_name, fy.year, fm.month FROM feed_months fm \
         JOIN feed_years fy ON fy.feed_id = fm.feed_id AND fy.year = fm.year \
         JOIN feeds f ON f.id = fm.feed_id \
         WHERE fm.id = ? AND fm.active = 1 AND fy.active = 1 AND f.active = 1",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn linked_months(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
) -> Result<Vec<i64>, sqlx::Error> {
    sqlx::query_scalar("SELECT month FROM feed_months WHERE feed_id=? AND year=?")
        .bind(feed_id)
        .bind(year)
        .fetch_all(pool)
        .await
}

pub async fn due_months(pool: &SqlitePool) -> Result<Vec<DueMonth>, sqlx::Error> {
    let query = format!(
        "SELECT fm.id, fm.feed_id, fm.year, fm.month, \
         f.refresh_interval_seconds AS override_seconds, fm.next_refresh_at \
         FROM feed_months fm JOIN feeds f ON f.id=fm.feed_id \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         WHERE {ACTIVE_SCOPE_PREDICATE}"
    );
    sqlx::query_as::<_, DueMonth>(&query).fetch_all(pool).await
}

pub async fn clear_next_refresh(pool: &SqlitePool, id: &str) -> Result<(), sqlx::Error> {
    sqlx::query("UPDATE feed_months SET next_refresh_at=NULL WHERE id=?")
        .bind(id)
        .execute(pool)
        .await?;
    Ok(())
}

pub async fn set_next_refresh(
    pool: &SqlitePool,
    id: &str,
    next_refresh_at: &str,
) -> Result<(), sqlx::Error> {
    sqlx::query("UPDATE feed_months SET next_refresh_at=? WHERE id=?")
        .bind(next_refresh_at)
        .bind(id)
        .execute(pool)
        .await?;
    Ok(())
}

pub async fn active_ids_for_month(
    pool: &SqlitePool,
    month_id: Option<&str>,
) -> Result<Vec<String>, sqlx::Error> {
    let query = format!(
        "SELECT fm.id FROM feed_months fm \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id WHERE fm.id=? AND {ACTIVE_SCOPE_PREDICATE}"
    );
    sqlx::query_scalar(&query)
        .bind(month_id)
        .fetch_all(pool)
        .await
}

pub async fn active_ids_for_year(
    pool: &SqlitePool,
    feed_id: &str,
    year: Option<i64>,
) -> Result<Vec<String>, sqlx::Error> {
    let query = format!(
        "SELECT fm.id FROM feed_months fm \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id WHERE fm.feed_id=? AND fm.year=? AND {ACTIVE_SCOPE_PREDICATE} \
         ORDER BY fm.month"
    );
    sqlx::query_scalar(&query)
        .bind(feed_id)
        .bind(year)
        .fetch_all(pool)
        .await
}

pub async fn active_ids_for_feed(
    pool: &SqlitePool,
    feed_id: &str,
) -> Result<Vec<String>, sqlx::Error> {
    let query = format!(
        "SELECT fm.id FROM feed_months fm \
         JOIN feed_years fy ON fy.feed_id=fm.feed_id AND fy.year=fm.year \
         JOIN feeds f ON f.id=fm.feed_id WHERE fm.feed_id=? AND {ACTIVE_SCOPE_PREDICATE} \
         ORDER BY fm.year,fm.month"
    );
    sqlx::query_scalar(&query)
        .bind(feed_id)
        .fetch_all(pool)
        .await
}

pub async fn record_attempt(
    pool: &SqlitePool,
    id: &str,
    now: &str,
    result: &str,
    error: Option<&str>,
) -> Result<(), sqlx::Error> {
    sqlx::query("UPDATE feed_months SET last_attempt_at=?,last_result=?,last_error=? WHERE id=?")
        .bind(now)
        .bind(result)
        .bind(error)
        .bind(id)
        .execute(pool)
        .await?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn months_list_ascending_and_deletion_cascades_documents() {
        let (pool, path) = crate::test_support::database().await;
        crate::repositories::feeds::create(&pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        crate::repositories::years::create(&pool, "feed", 2026)
            .await
            .unwrap();
        assert!(
            create(
                &pool,
                "dec",
                "feed",
                2026,
                12,
                "yandex_disk",
                "https://example.test/12"
            )
            .await
            .unwrap()
        );
        assert!(
            create(
                &pool,
                "jan",
                "feed",
                2026,
                1,
                "yandex_disk",
                "https://example.test/1"
            )
            .await
            .unwrap()
        );
        assert!(
            !create(
                &pool,
                "bad",
                "feed",
                2025,
                1,
                "yandex_disk",
                "https://example.test/x"
            )
            .await
            .unwrap()
        );
        assert_eq!(
            list(&pool, "feed", 2026)
                .await
                .unwrap()
                .iter()
                .map(|month| month.id.as_str())
                .collect::<Vec<_>>(),
            vec!["jan", "dec"]
        );
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES ('doc', 'jan', '/doc.pdf', 'doc.pdf', 'https://example.test/doc.pdf', 'fp', 1)")
            .execute(&pool)
            .await
            .unwrap();
        assert!(delete(&pool, "jan").await.unwrap());
        let documents: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM source_documents")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(documents, 0);
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn active_scope_filters_archived_feed_year_and_month() {
        let (pool, path) = crate::test_support::database().await;
        crate::repositories::feeds::create(&pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        crate::repositories::years::create(&pool, "feed", 2026)
            .await
            .unwrap();
        create(
            &pool,
            "active",
            "feed",
            2026,
            1,
            "yandex_disk",
            "https://example.test/1",
        )
        .await
        .unwrap();
        create(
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
        set_active(&pool, "archived-month", false).await.unwrap();
        assert_eq!(
            active_scope(&pool, "active").await.unwrap(),
            Some(("feed".into(), 2026))
        );
        assert_eq!(active_scope(&pool, "archived-month").await.unwrap(), None);
        assert_eq!(
            active_ids_for_year(&pool, "feed", Some(2026))
                .await
                .unwrap(),
            vec!["active"]
        );
        crate::repositories::years::set_active(&pool, "feed", 2026, false)
            .await
            .unwrap();
        assert_eq!(active_scope(&pool, "active").await.unwrap(), None);
        assert!(active_ids_for_feed(&pool, "feed").await.unwrap().is_empty());
        crate::test_support::cleanup(pool, path).await;
    }
}
