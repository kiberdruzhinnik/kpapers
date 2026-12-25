use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct Year {
    pub feed_id: String,
    pub year: i64,
    pub active: bool,
}

pub async fn list(pool: &SqlitePool, feed_id: &str) -> Result<Vec<Year>, sqlx::Error> {
    sqlx::query_as::<_, Year>(
        "SELECT feed_id, year, active FROM feed_years WHERE feed_id = ? ORDER BY year DESC",
    )
    .bind(feed_id)
    .fetch_all(pool)
    .await
}

pub async fn create(pool: &SqlitePool, feed_id: &str, year: i64) -> Result<bool, sqlx::Error> {
    let result = sqlx::query(
        "INSERT INTO feed_years (feed_id, year) SELECT id, ? FROM feeds WHERE id = ? AND active = 1",
    )
    .bind(year)
    .bind(feed_id)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn set_active(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
    active: bool,
) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("UPDATE feed_years SET active=? WHERE feed_id=? AND year=?")
        .bind(active)
        .bind(feed_id)
        .bind(year)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn delete(pool: &SqlitePool, feed_id: &str, year: i64) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("DELETE FROM feed_years WHERE feed_id=? AND year=?")
        .bind(feed_id)
        .bind(year)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn exists_active(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
) -> Result<bool, sqlx::Error> {
    sqlx::query_scalar(
        "SELECT EXISTS(SELECT 1 FROM feed_years y JOIN feeds f ON f.id=y.feed_id \
         WHERE y.feed_id=? AND y.year=? AND y.active=1 AND f.active=1)",
    )
    .bind(feed_id)
    .bind(year)
    .fetch_one(pool)
    .await
}

pub async fn active_export_info(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
) -> Result<Option<(String, i64)>, sqlx::Error> {
    sqlx::query_as(
        "SELECT f.display_name, fy.year FROM feeds f JOIN feed_years fy ON fy.feed_id = f.id \
         WHERE f.id = ? AND fy.year = ? AND f.active = 1 AND fy.active = 1",
    )
    .bind(feed_id)
    .bind(year)
    .fetch_optional(pool)
    .await
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn years_list_newest_first_and_cascade_deletion() {
        let (pool, path) = crate::test_support::database().await;
        crate::repositories::feeds::create(&pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        assert!(create(&pool, "feed", 2025).await.unwrap());
        assert!(create(&pool, "feed", 2026).await.unwrap());
        assert!(create(&pool, "feed", 2024).await.unwrap());
        assert!(!create(&pool, "missing", 2026).await.unwrap());
        assert_eq!(
            list(&pool, "feed")
                .await
                .unwrap()
                .iter()
                .map(|year| year.year)
                .collect::<Vec<_>>(),
            vec![2026, 2025, 2024]
        );
        assert!(exists_active(&pool, "feed", 2026).await.unwrap());
        assert!(set_active(&pool, "feed", 2026, false).await.unwrap());
        assert!(!exists_active(&pool, "feed", 2026).await.unwrap());
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('month', 'feed', 2026, 1, 'yandex_disk', 'https://example.test/1')")
            .execute(&pool)
            .await
            .unwrap();
        assert!(delete(&pool, "feed", 2026).await.unwrap());
        let months: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM feed_months")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(months, 0);
        crate::test_support::cleanup(pool, path).await;
    }
}
