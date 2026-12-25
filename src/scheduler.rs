use sqlx::SqlitePool;
use std::time::Duration;

use crate::services::refresh;

pub async fn run(pool: SqlitePool) {
    let mut ticker = tokio::time::interval(Duration::from_secs(5));
    loop {
        ticker.tick().await;
        refresh::run_tick(&pool).await;
    }
}
