use serde::Serialize;
use sqlx::{FromRow, SqlitePool};

#[derive(Serialize, FromRow, Clone, Debug, PartialEq, Eq)]
pub struct Search {
    pub id: String,
    pub feed_id: String,
    pub feed_name: String,
    pub term: String,
    pub year: i64,
    pub last_attempt_at: Option<String>,
    pub last_result: Option<String>,
    pub last_error: Option<String>,
}

#[derive(Serialize, FromRow, Debug, PartialEq, Eq)]
pub struct DiscoveredThread {
    pub id: String,
    pub title: String,
    pub canonical_url: String,
    pub month: i64,
    pub first_seen_at: String,
    pub last_seen_at: String,
}

pub struct DiscoveredThreadInput<'a> {
    pub title: &'a str,
    pub canonical_url: &'a str,
    pub month: i64,
}

pub async fn get(pool: &SqlitePool, id: &str) -> Result<Option<Search>, sqlx::Error> {
    sqlx::query_as::<_, Search>(
        "SELECT s.id, s.feed_id, f.display_name AS feed_name, s.term, s.year, \
                s.last_attempt_at, s.last_result, s.last_error \
         FROM feed_searches s JOIN feeds f ON f.id=s.feed_id WHERE s.id=?",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn list(pool: &SqlitePool) -> Result<Vec<Search>, sqlx::Error> {
    sqlx::query_as::<_, Search>(
        "SELECT s.id, s.feed_id, f.display_name AS feed_name, s.term, s.year, \
                s.last_attempt_at, s.last_result, s.last_error \
         FROM feed_searches s JOIN feeds f ON f.id=s.feed_id \
         ORDER BY f.display_name, s.created_at",
    )
    .fetch_all(pool)
    .await
}

pub async fn create(
    pool: &SqlitePool,
    id: &str,
    feed_id: &str,
    term: &str,
    year: i64,
) -> Result<(), sqlx::Error> {
    sqlx::query("INSERT INTO feed_searches (id, feed_id, term, year) VALUES (?, ?, ?, ?)")
        .bind(id)
        .bind(feed_id)
        .bind(term)
        .bind(year)
        .execute(pool)
        .await?;
    Ok(())
}

pub async fn current_criteria(
    pool: &SqlitePool,
    id: &str,
) -> Result<Option<(String, String, i64)>, sqlx::Error> {
    sqlx::query_as("SELECT feed_id, term, year FROM feed_searches WHERE id=?")
        .bind(id)
        .fetch_optional(pool)
        .await
}

pub async fn has_conflict(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
    exclude_id: &str,
) -> Result<bool, sqlx::Error> {
    sqlx::query_scalar(
        "SELECT EXISTS(SELECT 1 FROM feed_searches WHERE feed_id=? AND year=? AND id<>?)",
    )
    .bind(feed_id)
    .bind(year)
    .bind(exclude_id)
    .fetch_one(pool)
    .await
}

pub async fn update(
    pool: &SqlitePool,
    id: &str,
    feed_id: &str,
    term: &str,
    year: i64,
    criteria_changed: bool,
) -> Result<bool, sqlx::Error> {
    let mut transaction = pool.begin().await?;
    let result = sqlx::query(
        "UPDATE feed_searches SET feed_id=?, term=?, year=?, \
            last_attempt_at=CASE WHEN ? THEN NULL ELSE last_attempt_at END, \
            last_result=CASE WHEN ? THEN NULL ELSE last_result END, \
            last_error=CASE WHEN ? THEN NULL ELSE last_error END, \
            updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(feed_id)
    .bind(term)
    .bind(year)
    .bind(criteria_changed)
    .bind(criteria_changed)
    .bind(criteria_changed)
    .bind(id)
    .execute(&mut *transaction)
    .await?;
    if result.rows_affected() == 0 {
        return Ok(false);
    }
    if criteria_changed {
        sqlx::query("DELETE FROM discovered_threads WHERE search_id=?")
            .bind(id)
            .execute(&mut *transaction)
            .await?;
    }
    transaction.commit().await?;
    Ok(true)
}

pub async fn delete(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("DELETE FROM feed_searches WHERE id=?")
        .bind(id)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn exists(pool: &SqlitePool, id: &str) -> Result<bool, sqlx::Error> {
    sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM feed_searches WHERE id=?)")
        .bind(id)
        .fetch_one(pool)
        .await
}

pub async fn threads(
    pool: &SqlitePool,
    search_id: &str,
) -> Result<Vec<DiscoveredThread>, sqlx::Error> {
    sqlx::query_as::<_, DiscoveredThread>(
        "SELECT id, title, canonical_url, month, first_seen_at, last_seen_at \
         FROM discovered_threads WHERE search_id=? \
         ORDER BY month, last_seen_at DESC, title",
    )
    .bind(search_id)
    .fetch_all(pool)
    .await
}

pub async fn manual_urls(
    pool: &SqlitePool,
    search_id: &str,
) -> Result<Vec<(i64, String)>, sqlx::Error> {
    sqlx::query_as("SELECT month, url FROM manual_search_month_urls WHERE search_id=?")
        .bind(search_id)
        .fetch_all(pool)
        .await
}

pub async fn set_manual_url(
    pool: &SqlitePool,
    search_id: &str,
    month: i64,
    url: &str,
) -> Result<u64, sqlx::Error> {
    let result = sqlx::query(
        "INSERT INTO manual_search_month_urls (search_id, month, url) VALUES (?, ?, ?) \
         ON CONFLICT(search_id, month) DO UPDATE SET url=excluded.url, updated_at=CURRENT_TIMESTAMP",
    )
    .bind(search_id)
    .bind(month)
    .bind(url)
    .execute(pool)
    .await?;
    Ok(result.rows_affected())
}

pub async fn remove_manual_url(
    pool: &SqlitePool,
    search_id: &str,
    month: i64,
) -> Result<bool, sqlx::Error> {
    let result = sqlx::query("DELETE FROM manual_search_month_urls WHERE search_id=? AND month=?")
        .bind(search_id)
        .bind(month)
        .execute(pool)
        .await?;
    Ok(result.rows_affected() > 0)
}

pub async fn due_ids(pool: &SqlitePool) -> Result<Vec<String>, sqlx::Error> {
    sqlx::query_scalar(
        "SELECT s.id FROM feed_searches s JOIN feeds f ON f.id=s.feed_id \
         WHERE f.active=1 AND length(trim(s.term))>0 AND s.year BETWEEN 1 AND 9999 \
         ORDER BY s.created_at, s.id",
    )
    .fetch_all(pool)
    .await
}

pub async fn target(
    pool: &SqlitePool,
    search_id: &str,
) -> Result<Option<(String, String, i64)>, sqlx::Error> {
    sqlx::query_as(
        "SELECT s.term, s.feed_id, s.year FROM feed_searches s \
         JOIN feeds f ON f.id=s.feed_id WHERE s.id=?",
    )
    .bind(search_id)
    .fetch_optional(pool)
    .await
}

pub async fn persist_discovery(
    pool: &SqlitePool,
    search_id: &str,
    threads: &[DiscoveredThreadInput<'_>],
    now: &str,
) -> Result<(), sqlx::Error> {
    let mut transaction = pool.begin().await?;
    for thread in threads {
        sqlx::query(
            "INSERT INTO discovered_threads \
                (id, search_id, title, canonical_url, month, first_seen_at, last_seen_at) \
             VALUES (?, ?, ?, ?, ?, ?, ?) \
             ON CONFLICT(search_id, canonical_url) DO UPDATE SET \
                title=excluded.title, month=excluded.month, last_seen_at=excluded.last_seen_at",
        )
        .bind(uuid::Uuid::new_v4().to_string())
        .bind(search_id)
        .bind(thread.title)
        .bind(thread.canonical_url)
        .bind(thread.month)
        .bind(now)
        .bind(now)
        .execute(&mut *transaction)
        .await?;
    }
    sqlx::query(
        "UPDATE feed_searches SET last_attempt_at=?, last_result='success', \
            last_error=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(now)
    .bind(search_id)
    .execute(&mut *transaction)
    .await?;
    transaction.commit().await
}

pub async fn record_failure(
    pool: &SqlitePool,
    search_id: &str,
    now: &str,
    error: &str,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE feed_searches SET last_attempt_at=?, last_result='failure', \
            last_error=?, updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(now)
    .bind(error)
    .bind(search_id)
    .execute(pool)
    .await?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    async fn seed(pool: &SqlitePool) {
        crate::repositories::feeds::create(pool, "feed-b", "Beta", "", None)
            .await
            .unwrap();
        crate::repositories::feeds::create(pool, "feed-a", "Alpha", "", None)
            .await
            .unwrap();
        crate::repositories::feeds::create(pool, "archived", "Archived", "", None)
            .await
            .unwrap();
        crate::repositories::feeds::set_active(pool, "archived", false)
            .await
            .unwrap();
        create(pool, "search-b", "feed-b", "term", 2026)
            .await
            .unwrap();
        create(pool, "search-a", "feed-a", "term", 2026)
            .await
            .unwrap();
        create(pool, "archived-search", "archived", "term", 2026)
            .await
            .unwrap();
    }

    #[tokio::test]
    async fn search_queries_order_filter_and_apply_criteria_changes() {
        let (pool, path) = crate::test_support::database().await;
        seed(&pool).await;
        let searches = list(&pool).await.unwrap();
        assert_eq!(
            searches
                .iter()
                .map(|search| search.id.as_str())
                .collect::<Vec<_>>(),
            vec!["search-a", "archived-search", "search-b"]
        );
        assert_eq!(
            get(&pool, "search-a").await.unwrap().unwrap().feed_name,
            "Alpha"
        );
        assert!(exists(&pool, "search-a").await.unwrap());
        assert!(!exists(&pool, "missing").await.unwrap());
        assert!(
            create(&pool, "duplicate", "feed-a", "other", 2026)
                .await
                .is_err()
        );
        assert!(
            has_conflict(&pool, "feed-a", 2026, "search-b")
                .await
                .unwrap()
        );
        assert!(
            !has_conflict(&pool, "feed-a", 2026, "search-a")
                .await
                .unwrap()
        );
        assert_eq!(
            current_criteria(&pool, "search-a").await.unwrap(),
            Some(("feed-a".into(), "term".into(), 2026))
        );

        persist_discovery(
            &pool,
            "search-a",
            &[DiscoveredThreadInput {
                title: "Thread",
                canonical_url: "https://forum.example/threads/one.1/",
                month: 3,
            }],
            "2026-11-29T12:00:00+00:00",
        )
        .await
        .unwrap();
        assert_eq!(threads(&pool, "search-a").await.unwrap().len(), 1);

        assert!(
            update(&pool, "search-a", "feed-a", "term", 2026, false)
                .await
                .unwrap()
        );
        assert_eq!(threads(&pool, "search-a").await.unwrap().len(), 1);
        assert!(
            update(&pool, "search-a", "feed-a", "new term", 2027, true)
                .await
                .unwrap()
        );
        assert!(threads(&pool, "search-a").await.unwrap().is_empty());
        assert!(
            !update(&pool, "missing", "feed-a", "term", 2026, false)
                .await
                .unwrap()
        );
        assert!(delete(&pool, "search-a").await.unwrap());
        assert!(!delete(&pool, "search-a").await.unwrap());
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn discovery_queries_filter_due_searches_and_track_outcomes() {
        let (pool, path) = crate::test_support::database().await;
        seed(&pool).await;
        sqlx::query(
            "UPDATE feed_searches SET created_at='2026-01-01 00:00:00' WHERE id='search-b'",
        )
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "UPDATE feed_searches SET created_at='2026-01-02 00:00:00' WHERE id='search-a'",
        )
        .execute(&pool)
        .await
        .unwrap();
        assert_eq!(due_ids(&pool).await.unwrap(), vec!["search-b", "search-a"]);
        assert_eq!(
            target(&pool, "search-a").await.unwrap(),
            Some(("term".into(), "feed-a".into(), 2026))
        );
        assert_eq!(target(&pool, "missing").await.unwrap(), None);

        persist_discovery(
            &pool,
            "search-a",
            &[
                DiscoveredThreadInput {
                    title: "First",
                    canonical_url: "https://forum.example/threads/one.1/",
                    month: 12,
                },
                DiscoveredThreadInput {
                    title: "Second",
                    canonical_url: "https://forum.example/threads/two.2/",
                    month: 3,
                },
            ],
            "2026-11-29T12:00:00+00:00",
        )
        .await
        .unwrap();
        let first_seen: String = sqlx::query_scalar(
            "SELECT first_seen_at FROM discovered_threads \
             WHERE canonical_url='https://forum.example/threads/one.1/'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        persist_discovery(
            &pool,
            "search-a",
            &[DiscoveredThreadInput {
                title: "First renamed",
                canonical_url: "https://forum.example/threads/one.1/",
                month: 12,
            }],
            "2026-11-30T12:00:00+00:00",
        )
        .await
        .unwrap();
        let rows = threads(&pool, "search-a").await.unwrap();
        assert_eq!(
            rows.iter()
                .map(|row| row.title.as_str())
                .collect::<Vec<_>>(),
            vec!["Second", "First renamed"]
        );
        assert_eq!(rows[1].first_seen_at, first_seen);
        assert_eq!(rows[1].last_seen_at, "2026-11-30T12:00:00+00:00");
        let search = get(&pool, "search-a").await.unwrap().unwrap();
        assert_eq!(search.last_result.as_deref(), Some("success"));
        assert_eq!(search.last_error, None);

        record_failure(
            &pool,
            "search-a",
            "2026-12-01T00:00:00+00:00",
            "unavailable",
        )
        .await
        .unwrap();
        let search = get(&pool, "search-a").await.unwrap().unwrap();
        assert_eq!(search.last_result.as_deref(), Some("failure"));
        assert_eq!(search.last_error.as_deref(), Some("unavailable"));
        assert_eq!(threads(&pool, "search-a").await.unwrap().len(), 2);
        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn manual_url_queries_are_month_scoped() {
        let (pool, path) = crate::test_support::database().await;
        seed(&pool).await;
        assert_eq!(
            set_manual_url(&pool, "search-a", 2, "https://forum.example/threads/feb.2/")
                .await
                .unwrap(),
            1
        );
        assert_eq!(
            set_manual_url(
                &pool,
                "search-a",
                2,
                "https://forum.example/threads/feb-new.2/"
            )
            .await
            .unwrap(),
            1
        );
        assert_eq!(
            manual_urls(&pool, "search-a").await.unwrap(),
            vec![(2, "https://forum.example/threads/feb-new.2/".to_owned())]
        );
        assert!(manual_urls(&pool, "search-b").await.unwrap().is_empty());
        assert!(
            set_manual_url(&pool, "missing", 1, "https://forum.example/x/")
                .await
                .is_err()
        );
        assert!(remove_manual_url(&pool, "search-a", 2).await.unwrap());
        assert!(!remove_manual_url(&pool, "search-a", 2).await.unwrap());
        assert!(manual_urls(&pool, "search-a").await.unwrap().is_empty());
        crate::test_support::cleanup(pool, path).await;
    }
}
