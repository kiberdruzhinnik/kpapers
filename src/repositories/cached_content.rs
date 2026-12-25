use sqlx::{FromRow, SqlitePool};

#[derive(FromRow)]
pub struct CachedMetadata {
    pub characters: i64,
    pub page_count: i64,
    pub first_page_text: String,
}

pub struct CachedContentInput<'a> {
    pub document_id: &'a str,
    pub content_fingerprint: &'a str,
    pub extracted_text: &'a str,
    pub first_page_text: &'a str,
    pub sanitized_html: &'a str,
    pub page_count: i64,
}

pub async fn fingerprint(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<Option<String>, sqlx::Error> {
    sqlx::query_scalar("SELECT content_fingerprint FROM cached_content WHERE document_id = ?")
        .bind(document_id)
        .fetch_optional(pool)
        .await
}

pub async fn metadata(
    pool: &SqlitePool,
    document_id: &str,
) -> Result<Option<CachedMetadata>, sqlx::Error> {
    sqlx::query_as::<_, CachedMetadata>(
        "SELECT length(extracted_text) AS characters, page_count, first_page_text \
         FROM cached_content WHERE document_id = ?",
    )
    .bind(document_id)
    .fetch_optional(pool)
    .await
}

pub async fn upsert(
    pool: &SqlitePool,
    content: &CachedContentInput<'_>,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, \
         first_page_text, sanitized_html, page_count) VALUES (?, ?, ?, ?, ?, ?) \
         ON CONFLICT(document_id) DO UPDATE SET \
         content_fingerprint=excluded.content_fingerprint, extracted_text=excluded.extracted_text, \
         first_page_text=excluded.first_page_text, sanitized_html=excluded.sanitized_html, \
         page_count=excluded.page_count, processed_at=CURRENT_TIMESTAMP",
    )
    .bind(content.document_id)
    .bind(content.content_fingerprint)
    .bind(content.extracted_text)
    .bind(content.first_page_text)
    .bind(content.sanitized_html)
    .bind(content.page_count)
    .execute(pool)
    .await?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    async fn insert_document(pool: &SqlitePool) {
        crate::repositories::feeds::create(pool, "feed", "Feed", "", None)
            .await
            .unwrap();
        crate::repositories::years::create(pool, "feed", 2026)
            .await
            .unwrap();
        crate::repositories::months::create(
            pool,
            "month",
            "feed",
            2026,
            1,
            "yandex_disk",
            "https://example.test/1",
        )
        .await
        .unwrap();
        sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) VALUES ('doc', 'month', '/doc.pdf', 'doc.pdf', 'https://example.test/doc.pdf', 'fp', 1)")
            .execute(pool)
            .await
            .unwrap();
    }

    #[tokio::test]
    async fn cached_content_upserts_and_reads_fingerprint_and_metadata() {
        let (pool, path) = crate::test_support::database().await;
        insert_document(&pool).await;
        assert_eq!(fingerprint(&pool, "doc").await.unwrap(), None);
        assert!(metadata(&pool, "doc").await.unwrap().is_none());

        upsert(
            &pool,
            &CachedContentInput {
                document_id: "doc",
                content_fingerprint: "fp-1",
                extracted_text: "hello",
                first_page_text: "hello",
                sanitized_html: "<p>hello</p>",
                page_count: 1,
            },
        )
        .await
        .unwrap();
        upsert(
            &pool,
            &CachedContentInput {
                document_id: "doc",
                content_fingerprint: "fp-2",
                extracted_text: "longer text",
                first_page_text: "longer",
                sanitized_html: "<p>longer</p>",
                page_count: 2,
            },
        )
        .await
        .unwrap();
        assert_eq!(
            fingerprint(&pool, "doc").await.unwrap().as_deref(),
            Some("fp-2")
        );
        let metadata = metadata(&pool, "doc").await.unwrap().unwrap();
        assert_eq!(metadata.characters, 11);
        assert_eq!(metadata.page_count, 2);
        assert_eq!(metadata.first_page_text, "longer");
        crate::test_support::cleanup(pool, path).await;
    }
}
