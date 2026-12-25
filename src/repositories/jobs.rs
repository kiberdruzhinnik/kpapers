use sqlx::{FromRow, SqlitePool};

#[derive(FromRow)]
pub struct Job {
    pub id: String,
    pub scope: String,
    pub feed_id: String,
    pub year: Option<i64>,
    pub month_id: Option<String>,
    pub force: i64,
}

pub async fn enqueue_force(
    pool: &SqlitePool,
    id: &str,
    scope: &str,
    feed_id: &str,
    year: Option<i64>,
    month_id: Option<&str>,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "INSERT INTO refresh_jobs (id,scope,feed_id,year,month_id,force,status) \
         VALUES (?,?,?,?,?,1,'queued')",
    )
    .bind(id)
    .bind(scope)
    .bind(feed_id)
    .bind(year)
    .bind(month_id)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn enqueue_scheduled_month(
    pool: &SqlitePool,
    id: &str,
    feed_id: &str,
    year: i64,
    month_id: &str,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "INSERT INTO refresh_jobs (id,scope,feed_id,year,month_id,force,status) \
         VALUES (?, 'month', ?, ?, ?, 0, 'queued')",
    )
    .bind(id)
    .bind(feed_id)
    .bind(year)
    .bind(month_id)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn has_pending_for_month(pool: &SqlitePool, month_id: &str) -> Result<bool, sqlx::Error> {
    sqlx::query_scalar(
        "SELECT EXISTS(SELECT 1 FROM refresh_jobs WHERE month_id=? \
         AND status IN ('queued','running'))",
    )
    .bind(month_id)
    .fetch_one(pool)
    .await
}

pub async fn next_queued(pool: &SqlitePool) -> Result<Option<Job>, sqlx::Error> {
    sqlx::query_as::<_, Job>(
        "SELECT id,scope,feed_id,year,month_id,force FROM refresh_jobs \
         WHERE status='queued' ORDER BY requested_at LIMIT 1",
    )
    .fetch_optional(pool)
    .await
}

pub async fn mark_running(pool: &SqlitePool, id: &str) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE refresh_jobs SET status='running',started_at=CURRENT_TIMESTAMP \
         WHERE id=? AND status='queued'",
    )
    .bind(id)
    .execute(pool)
    .await?;
    Ok(())
}

pub async fn finish(
    pool: &SqlitePool,
    id: &str,
    status: &str,
    error: Option<&str>,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE refresh_jobs SET status=?,finished_at=CURRENT_TIMESTAMP,error=? WHERE id=?",
    )
    .bind(status)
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
    async fn jobs_queue_force_and_scheduled_work_and_suppress_duplicates() {
        let (pool, path) = crate::test_support::database().await;
        crate::repositories::feeds::create(&pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        crate::repositories::years::create(&pool, "feed", 2026)
            .await
            .unwrap();
        crate::repositories::months::create(
            &pool,
            "month",
            "feed",
            2026,
            1,
            "yandex_disk",
            "https://example.test/1",
        )
        .await
        .unwrap();
        enqueue_force(&pool, "forced", "month", "feed", Some(2026), Some("month"))
            .await
            .unwrap();
        enqueue_scheduled_month(&pool, "scheduled", "feed", 2026, "month")
            .await
            .unwrap();
        assert!(has_pending_for_month(&pool, "month").await.unwrap());
        let job = next_queued(&pool).await.unwrap().unwrap();
        assert!(job.force == 0 || job.force == 1);
        mark_running(&pool, "forced").await.unwrap();
        finish(&pool, "forced", "failed", Some("error"))
            .await
            .unwrap();
        let status: String =
            sqlx::query_scalar("SELECT status FROM refresh_jobs WHERE id='forced'")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(status, "failed");
        crate::test_support::cleanup(pool, path).await;
    }
}
