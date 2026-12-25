use sqlx::SqlitePool;

pub async fn get(pool: &SqlitePool, key: &str) -> Result<Option<String>, sqlx::Error> {
    sqlx::query_scalar::<_, String>("SELECT value FROM application_settings WHERE key=?")
        .bind(key)
        .fetch_optional(pool)
        .await
}

pub async fn set(pool: &SqlitePool, key: &str, value: &str) -> Result<(), sqlx::Error> {
    sqlx::query(
        "INSERT INTO application_settings (key, value) VALUES (?, ?) \
         ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP",
    )
    .bind(key)
    .bind(value)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn delete(pool: &SqlitePool, key: &str) -> Result<(), sqlx::Error> {
    sqlx::query("DELETE FROM application_settings WHERE key=?")
        .bind(key)
        .execute(pool)
        .await?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn settings_round_trip_and_delete() {
        let (pool, path) = crate::test_support::database().await;
        assert_eq!(get(&pool, "proxy_url").await.unwrap(), None);
        set(&pool, "proxy_url", "http://proxy.example")
            .await
            .unwrap();
        assert_eq!(
            get(&pool, "proxy_url").await.unwrap().as_deref(),
            Some("http://proxy.example")
        );
        set(&pool, "proxy_url", "http://other.example")
            .await
            .unwrap();
        assert_eq!(
            get(&pool, "proxy_url").await.unwrap().as_deref(),
            Some("http://other.example")
        );
        delete(&pool, "proxy_url").await.unwrap();
        assert_eq!(get(&pool, "proxy_url").await.unwrap(), None);
        crate::test_support::cleanup(pool, path).await;
    }
}
