use sqlx::SqlitePool;

use crate::{
    error::AppError,
    feed_api::{DiscoveryResult, Feed, FeedInput, Month, QueuedRefresh, Year},
};

pub(crate) fn valid_feed_input(input: &FeedInput) -> bool {
    crate::domain::valid_feed_input(&input.display_name, input.refresh_interval_seconds)
}

pub(crate) async fn set_promotion_override(
    pool: &SqlitePool,
    document_id: &str,
    value: Option<&str>,
) -> Result<(), AppError> {
    if !crate::domain::valid_promotion_override(value) {
        return Err(AppError::InvalidInput);
    }
    let updated = crate::repositories::documents::set_promotion_override(pool, document_id, value)
        .await
        .map_err(|_| AppError::internal("set_promotion_override"))?;
    if !updated {
        return Err(AppError::NotFound);
    }
    Ok(())
}

pub(crate) async fn force_feed_refresh(
    pool: &SqlitePool,
    feed_id: &str,
) -> Result<QueuedRefresh, AppError> {
    let exists = crate::repositories::feeds::exists_active(pool, feed_id)
        .await
        .map_err(|_| AppError::internal("find_active_feed"))?;
    if !exists {
        return Err(AppError::NotFound);
    }
    queue_force(pool, "feed", feed_id, None, None).await
}

pub(crate) async fn force_year_refresh(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
) -> Result<QueuedRefresh, AppError> {
    let exists = crate::repositories::years::exists_active(pool, feed_id, year)
        .await
        .map_err(|_| AppError::internal("find_active_year"))?;
    if !exists {
        return Err(AppError::NotFound);
    }
    queue_force(pool, "year", feed_id, Some(year), None).await
}

pub(crate) async fn force_month_refresh(
    pool: &SqlitePool,
    month_id: &str,
) -> Result<QueuedRefresh, AppError> {
    let row = crate::repositories::months::active_scope(pool, month_id)
        .await
        .map_err(|_| AppError::internal("find_active_month"))?
        .ok_or(AppError::NotFound)?;
    queue_force(pool, "month", &row.0, Some(row.1), Some(month_id)).await
}

async fn queue_force(
    pool: &SqlitePool,
    scope: &str,
    feed_id: &str,
    year: Option<i64>,
    month_id: Option<&str>,
) -> Result<QueuedRefresh, AppError> {
    let job_id = uuid::Uuid::new_v4().to_string();
    crate::repositories::jobs::enqueue_force(pool, &job_id, scope, feed_id, year, month_id)
        .await
        .map_err(|_| AppError::internal("enqueue_refresh"))?;
    Ok(QueuedRefresh {
        job_id,
        status: "queued",
    })
}

pub(crate) async fn discover_month(
    pool: &SqlitePool,
    month_id: &str,
) -> Result<DiscoveryResult, AppError> {
    let (provider, source_url, feed_id) =
        crate::repositories::months::active_discovery_target(pool, month_id)
            .await
            .map_err(|_| AppError::internal("load_discovery_target"))?
            .ok_or(AppError::NotFound)?;
    let proxy = crate::proxy::resolve_for_feed(pool, &feed_id)
        .await
        .map_err(|_| AppError::Upstream)?;
    let provider = crate::providers::dispatch::Provider::for_source(&provider, &source_url)
        .map_err(|_| AppError::InvalidInput)?;
    let files = provider
        .list(&source_url, &proxy)
        .await
        .map_err(|_| AppError::Upstream)?;
    for file in &files {
        let document = crate::repositories::documents::DiscoveredDocument {
            provider_file_id: &file.provider_id,
            source_path: &file.path,
            filename: &file.filename,
            source_url: &file.public_url,
            content_fingerprint: &file.fingerprint,
            size_bytes: file.size as i64,
            provider_modified_at: file.modified.as_deref(),
        };
        crate::repositories::documents::upsert_discovered(pool, month_id, &document)
            .await
            .map_err(|_| AppError::internal("save_discovered_document"))?;
    }
    Ok(DiscoveryResult {
        discovered_pdfs: files.len(),
    })
}

pub(crate) async fn create_year(
    pool: &SqlitePool,
    feed_id: String,
    year: i64,
) -> Result<Year, AppError> {
    if !crate::domain::valid_year(year) {
        return Err(AppError::InvalidInput);
    }
    let inserted = crate::repositories::years::create(pool, &feed_id, year)
        .await
        .map_err(|_| AppError::Conflict)?;
    if !inserted {
        return Err(AppError::NotFound);
    }
    Ok(Year {
        feed_id,
        year,
        active: true,
    })
}

pub(crate) async fn create_month(
    pool: &SqlitePool,
    feed_id: &str,
    year: i64,
    month: i64,
    source_url: &str,
) -> Result<Month, AppError> {
    if !crate::domain::valid_month(month) {
        return Err(AppError::InvalidInput);
    }
    let provider =
        crate::providers::validate_source_url(source_url).map_err(|_| AppError::InvalidInput)?;
    let id = uuid::Uuid::new_v4().to_string();
    let inserted =
        crate::repositories::months::create(pool, &id, feed_id, year, month, provider, source_url)
            .await
            .map_err(|_| AppError::Conflict)?;
    if !inserted {
        return Err(AppError::NotFound);
    }
    let record = crate::repositories::months::get(pool, &id)
        .await
        .map_err(|_| AppError::internal("load_created_month"))?
        .ok_or_else(|| AppError::internal("find_created_month"))?;
    Ok(record)
}

pub(crate) async fn create(pool: &SqlitePool, input: FeedInput) -> Result<Feed, AppError> {
    if !valid_feed_input(&input) {
        return Err(AppError::InvalidInput);
    }
    let id = uuid::Uuid::new_v4().to_string();
    let feed = crate::repositories::feeds::create(
        pool,
        &id,
        input.display_name.trim(),
        input.description.trim(),
        input.refresh_interval_seconds,
    )
    .await
    .map_err(|_| AppError::internal("create_feed"))?;
    Ok(feed)
}

pub(crate) async fn update(
    pool: &SqlitePool,
    id: &str,
    input: FeedInput,
) -> Result<Feed, AppError> {
    if !valid_feed_input(&input) {
        return Err(AppError::InvalidInput);
    }
    let feed = crate::repositories::feeds::update(
        pool,
        id,
        input.display_name.trim(),
        input.description.trim(),
        input.refresh_interval_seconds,
    )
    .await
    .map_err(|_| AppError::internal("update_feed"))?
    .ok_or(AppError::NotFound)?;
    Ok(feed)
}
