use sqlx::{SqlitePool, sqlite::SqliteConnectOptions};
use std::str::FromStr;

pub async fn connect_and_migrate(database_url: &str) -> Result<SqlitePool, sqlx::Error> {
    let options = SqliteConnectOptions::from_str(database_url)?
        .create_if_missing(true)
        .foreign_keys(true);
    let pool = sqlx::sqlite::SqlitePoolOptions::new()
        .max_connections(5)
        .connect_with(options)
        .await?;

    sqlx::migrate!("./migrations").run(&pool).await?;
    Ok(pool)
}

#[cfg(test)]
mod tests {
    #[tokio::test]
    async fn proxy_migration_preserves_existing_feeds_and_defaults_to_inherit() {
        let pool = sqlx::sqlite::SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();

        for migration in [
            include_str!("../migrations/0001_initial.sql"),
            include_str!("../migrations/0002_archive_hierarchy.sql"),
            include_str!("../migrations/0003_feed_extraction_engine.sql"),
            include_str!("../migrations/0004_remove_feed_extraction_engine.sql"),
        ] {
            sqlx::raw_sql(migration).execute(&pool).await.unwrap();
        }

        sqlx::query("INSERT INTO feeds (id, slug, display_name, description) VALUES ('existing', 'existing', 'Existing feed', 'kept')")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::raw_sql(include_str!("../migrations/0005_proxy_settings.sql"))
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('existing', 2026)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('existing-month', 'existing', 2026, 11, 'yandex_disk', 'https://disk.yandex.ru/d/existing')")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::raw_sql(include_str!("../migrations/0006_forum_searches.sql"))
            .execute(&pool)
            .await
            .unwrap();

        let feed = sqlx::query_as::<_, (String, String, String, String, Option<String>)>(
            "SELECT id, display_name, description, proxy_mode, proxy_url FROM feeds WHERE id='existing'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(
            feed,
            (
                "existing".into(),
                "Existing feed".into(),
                "kept".into(),
                "inherit".into(),
                None
            )
        );
        let settings_table_exists: bool = sqlx::query_scalar(
            "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='application_settings')",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert!(settings_table_exists);
        let month: (String, String) = sqlx::query_as(
            "SELECT provider, source_url FROM feed_months WHERE id='existing-month'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(
            month,
            (
                "yandex_disk".into(),
                "https://disk.yandex.ru/d/existing".into()
            )
        );
        for table in ["feed_searches", "discovered_threads"] {
            let exists: bool = sqlx::query_scalar(
                "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)",
            )
            .bind(table)
            .fetch_one(&pool)
            .await
            .unwrap();
            assert!(exists, "missing {table}");
        }
        let interval: String = sqlx::query_scalar(
            "SELECT value FROM application_settings WHERE key='forum_discovery_interval_seconds'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(interval, "3600");
    }

    #[tokio::test]
    async fn forum_search_year_migration_preserves_searches_and_discovered_threads() {
        let pool = sqlx::sqlite::SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();

        for migration in [
            include_str!("../migrations/0001_initial.sql"),
            include_str!("../migrations/0002_archive_hierarchy.sql"),
            include_str!("../migrations/0003_feed_extraction_engine.sql"),
            include_str!("../migrations/0004_remove_feed_extraction_engine.sql"),
        ] {
            sqlx::raw_sql(migration).execute(&pool).await.unwrap();
        }
        sqlx::query("INSERT INTO feeds (id, slug, display_name) VALUES ('feed', 'feed', 'Feed')")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::raw_sql(include_str!("../migrations/0005_proxy_settings.sql"))
            .execute(&pool)
            .await
            .unwrap();
        sqlx::raw_sql(include_str!("../migrations/0006_forum_searches.sql"))
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_searches (id, feed_id, term, year, last_attempt_at, last_result, last_error) VALUES ('search-2026', 'feed', 'coffee', 2026, '2026-11-29T10:00:00Z', 'success', NULL)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO discovered_threads (id, search_id, title, canonical_url, month, first_seen_at, last_seen_at) VALUES ('thread-1', 'search-2026', 'Coffee (май 2026)', 'https://forum.example/threads/coffee.1/', 5, 'first-seen', 'last-seen')")
            .execute(&pool)
            .await
            .unwrap();

        sqlx::raw_sql(include_str!("../migrations/0007_forum_search_per_year.sql"))
            .execute(&pool)
            .await
            .unwrap();
        sqlx::raw_sql(include_str!(
            "../migrations/0008_manual_search_month_urls.sql"
        ))
        .execute(&pool)
        .await
        .unwrap();

        let search: (String, String, i64, Option<String>, Option<String>, Option<String>) =
            sqlx::query_as("SELECT id, term, year, last_attempt_at, last_result, last_error FROM feed_searches WHERE id='search-2026'")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(
            search,
            (
                "search-2026".into(),
                "coffee".into(),
                2026,
                Some("2026-11-29T10:00:00Z".into()),
                Some("success".into()),
                None,
            )
        );
        let thread: (String, String, i64, String, String) = sqlx::query_as(
            "SELECT id, title, month, first_seen_at, last_seen_at FROM discovered_threads WHERE id='thread-1'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(
            thread,
            (
                "thread-1".into(),
                "Coffee (май 2026)".into(),
                5,
                "first-seen".into(),
                "last-seen".into(),
            )
        );

        sqlx::query("INSERT INTO feed_searches (id, feed_id, term, year) VALUES ('search-2027', 'feed', 'coffee', 2027)")
            .execute(&pool)
            .await
            .unwrap();
        let duplicate_year = sqlx::query(
            "INSERT INTO feed_searches (id, feed_id, term, year) VALUES ('duplicate', 'feed', 'coffee', 2026)",
        )
        .execute(&pool)
        .await;
        assert!(duplicate_year.is_err());

        let foreign_key_violations: i64 =
            sqlx::query_scalar("SELECT COUNT(*) FROM pragma_foreign_key_check")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(foreign_key_violations, 0);
    }
}
