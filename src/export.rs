use axum::{
    extract::{Path, State},
    http::{StatusCode, header},
    response::Response,
};
use sqlx::SqlitePool;

use crate::services::export::{self, ExportScope};

pub async fn export_feed(
    Path(feed_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Response, StatusCode> {
    export_scope(&pool, ExportScope::Feed(&feed_id)).await
}

pub async fn export_year(
    Path((feed_id, year)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> Result<Response, StatusCode> {
    export_scope(&pool, ExportScope::Year(&feed_id, year)).await
}

pub async fn export_month(
    Path(month_id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Response, StatusCode> {
    export_scope(&pool, ExportScope::Month(&month_id)).await
}

pub(crate) async fn export_scope(
    pool: &SqlitePool,
    scope: ExportScope<'_>,
) -> Result<Response, StatusCode> {
    let (download_name, archive) = export::assemble(pool, scope)
        .await
        .map_err(crate::error::AppError::status)?;
    let disposition = format!("attachment; filename=\"{download_name}\"");
    Response::builder()
        .status(StatusCode::OK)
        .header(header::CONTENT_TYPE, "application/zip")
        .header(header::CONTENT_DISPOSITION, disposition)
        .header(header::CACHE_CONTROL, "no-store")
        .body(archive.into())
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}
