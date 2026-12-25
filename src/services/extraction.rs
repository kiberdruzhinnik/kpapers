use sqlx::SqlitePool;

use crate::{
    config::AppConfig,
    error::AppError,
    pdf_processing::{self, ExtractedText},
    providers::dispatch::Provider,
};

#[derive(Clone, Copy)]
pub enum Output {
    Cli,
    Publication,
}

pub fn process_pdf(
    filename: &str,
    bytes: &[u8],
    maximum_bytes: usize,
    output: Output,
) -> Result<(ExtractedText, &'static str), String> {
    let mut extracted = pdf_processing::extract_pdf(bytes, maximum_bytes)?;
    pdf_processing::repair_sponsr_title_from_filename(filename, &mut extracted);
    pdf_processing::remove_snmi_publication_timestamp(filename, &mut extracted);
    if matches!(output, Output::Publication) {
        extracted.html = pdf_processing::normalize_article_heading_html(&extracted.html, filename);
        extracted.markdown = pdf_processing::html_to_markdown(&extracted.html);
    }
    let classification = pdf_processing::classify_promotion(filename, &extracted.first_page);
    Ok((extracted, classification))
}

#[derive(serde::Serialize)]
pub struct ExtractionResult {
    pub status: &'static str,
    pub page_count: usize,
    pub characters: usize,
    pub first_page_sample: String,
}

pub(crate) async fn extract_document(
    pool: &SqlitePool,
    document_id: &str,
    force: bool,
    config: &AppConfig,
) -> Result<ExtractionResult, AppError> {
    let target = crate::repositories::documents::active_extraction_target(pool, document_id)
        .await
        .map_err(|_| AppError::internal("load_extraction_target"))?
        .ok_or(AppError::NotFound)?;
    let cache_fingerprint = crate::pdf_processing::cache_fingerprint(&target.content_fingerprint);
    let cached_fingerprint = crate::repositories::cached_content::fingerprint(pool, document_id)
        .await
        .map_err(|_| AppError::internal("load_cache_fingerprint"))?;
    if !force && cached_fingerprint.as_deref() == Some(cache_fingerprint.as_str()) {
        return cached_extraction_result(pool, document_id).await;
    }
    let maximum = config.max_pdf_bytes;
    let proxy = crate::proxy::resolve_for_feed(pool, &target.feed_id)
        .await
        .map_err(|_| AppError::Upstream)?;
    let result = async {
        let provider =
            Provider::for_source(&target.provider, &target.source_url).map_err(str::to_owned)?;
        let files = provider
            .list(&target.source_url, &proxy)
            .await
            .map_err(|error| provider_error(provider, "source listing", error, &proxy))?;
        let file = files
            .iter()
            .find(|f| f.path == target.source_path)
            .ok_or_else(|| {
                "source lookup failed: file is no longer present in the public folder".to_owned()
            })?;
        let bytes = provider
            .download(file, maximum as u64, &proxy)
            .await
            .map_err(|error| provider_error(provider, "download", error, &proxy))?;
        extract_and_store(
            pool,
            document_id,
            &target,
            &cache_fingerprint,
            &bytes,
            maximum,
        )
        .await
    }
    .await;
    match result {
        Ok((page_count, characters, first_page)) => Ok(ExtractionResult {
            status: "success",
            page_count,
            characters,
            first_page_sample: first_page.chars().take(500).collect(),
        }),
        Err(error) => {
            let error = proxy.redact_text(&safe_error_text(&error));
            crate::logging::service_failed("extract_document", &error);
            if crate::repositories::documents::mark_failure(pool, document_id, &error)
                .await
                .is_err()
            {
                AppError::internal("record_extraction_failure");
            }
            Err(AppError::Upstream)
        }
    }
}

async fn cached_extraction_result(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<ExtractionResult, AppError> {
    // A matching cache is the last known-good extraction. Restore the
    // document's publication/recovery state after a failed reprocess.
    crate::repositories::documents::mark_cache_restored(pool, document_id)
        .await
        .map_err(|_| AppError::internal("restore_cached_document"))?;
    let metadata = crate::repositories::cached_content::metadata(pool, document_id)
        .await
        .map_err(|_| AppError::internal("load_cache_metadata"))?
        .ok_or_else(|| AppError::internal("find_cache_metadata"))?;
    Ok(ExtractionResult {
        status: "cached",
        page_count: metadata.page_count as usize,
        characters: metadata.characters as usize,
        first_page_sample: metadata.first_page_text.chars().take(500).collect(),
    })
}

fn provider_error(
    provider: Provider,
    operation: &str,
    error: String,
    proxy: &crate::proxy::EffectiveProxy,
) -> String {
    if provider == Provider::Fixture {
        return error;
    }
    format!(
        "{operation} failed: {}",
        proxy.redact_text(&safe_error_text(&error))
    )
}

async fn extract_and_store(
    pool: &SqlitePool,
    document_id: &str,
    target: &crate::repositories::documents::ExtractionTarget,
    cache_fingerprint: &str,
    bytes: &[u8],
    maximum: usize,
) -> Result<(usize, usize, String), String> {
    let (extracted, classification) =
        process_pdf(&target.filename, bytes, maximum, Output::Publication)
            .map_err(|error| format!("PDF extraction failed: {}", safe_error_text(&error)))?;
    crate::repositories::cached_content::upsert(
        pool,
        &crate::repositories::cached_content::CachedContentInput {
            document_id,
            content_fingerprint: cache_fingerprint,
            extracted_text: &extracted.full_text,
            first_page_text: &extracted.first_page,
            sanitized_html: &extracted.html,
            page_count: extracted.page_count as i64,
        },
    )
    .await
    .map_err(|_| "cache update failed".to_owned())?;
    crate::repositories::documents::mark_success(pool, document_id, classification)
        .await
        .map_err(|_| "document status update failed".to_owned())?;
    Ok((
        extracted.page_count,
        extracted.full_text.chars().count(),
        extracted.first_page,
    ))
}

fn safe_error_text(error: &str) -> String {
    error
        .split_whitespace()
        .map(|part| {
            if part.contains("://") {
                "[URL redacted]"
            } else {
                part
            }
        })
        .collect::<Vec<_>>()
        .join(" ")
        .chars()
        .take(500)
        .collect()
}

#[cfg(test)]
mod safe_error_tests {
    use super::safe_error_text;

    #[test]
    fn redacts_urls_from_stored_document_errors() {
        let error = safe_error_text(
            "request failed for https://files.example/a.pdf?signature=secret: timeout",
        );
        assert_eq!(error, "request failed for [URL redacted] timeout");
        assert!(!error.contains("secret"));
    }
}
