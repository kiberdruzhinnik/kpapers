use axum::{
    extract::{Path, State},
    http::{StatusCode, header},
    response::{IntoResponse, Redirect, Response},
};
use chrono::{DateTime, Utc};
use sqlx::SqlitePool;

pub async fn render(Path(feed_id): Path<String>, State(pool): State<SqlitePool>) -> Response {
    let config = crate::config::AppConfig::runtime();
    match render_at(&pool, &feed_id, &config.public_base_url, Utc::now()).await {
        Ok(xml) => Response::builder()
            .status(StatusCode::OK)
            .header(header::CONTENT_TYPE, "application/rss+xml; charset=utf-8")
            .body(xml.into())
            .unwrap_or_else(|_| StatusCode::INTERNAL_SERVER_ERROR.into_response()),
        Err(status) => status.into_response(),
    }
}

pub async fn render_at(
    pool: &SqlitePool,
    feed_id: &str,
    base_url: &str,
    now: DateTime<Utc>,
) -> Result<String, StatusCode> {
    crate::services::rss::render_at(pool, feed_id, base_url, now)
        .await
        .map_err(crate::error::AppError::status)
}

pub async fn download(Path(document_id): Path<String>, State(pool): State<SqlitePool>) -> Response {
    document_redirect(pool, document_id, true).await
}

pub async fn review_download(
    Path(document_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Response {
    document_redirect(pool, document_id, false).await
}

async fn document_redirect(pool: SqlitePool, document_id: String, public_only: bool) -> Response {
    match crate::services::rss::download_target(&pool, &document_id, public_only).await {
        Ok(target) => Redirect::temporary(target.as_str()).into_response(),
        Err(error) => error.into_response(),
    }
}
