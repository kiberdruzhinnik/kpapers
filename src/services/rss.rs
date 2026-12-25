use chrono::{DateTime, NaiveDate, NaiveDateTime, TimeZone, Utc};
use sqlx::SqlitePool;

use crate::{
    error::AppError,
    repositories::publications::{self, RssItem},
};

pub(crate) async fn render_at(
    pool: &SqlitePool,
    feed_id: &str,
    base_url: &str,
    now: DateTime<Utc>,
) -> Result<String, AppError> {
    let feed = publications::rss_feed(pool, feed_id)
        .await
        .map_err(|_| AppError::internal("load_rss_feed"))?
        .ok_or(AppError::NotFound)?;
    let items = publications::rss_items(pool, &feed.id)
        .await
        .map_err(|_| AppError::internal("load_rss_items"))?;
    let self_url = format!("{}/feeds/{}", base_url.trim_end_matches('/'), feed.id);
    let mut xml = format!(
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<rss version=\"2.0\" xmlns:atom=\"http://www.w3.org/2005/Atom\" xmlns:content=\"http://purl.org/rss/1.0/modules/content/\"><channel><title>{}</title><link>{}</link><description>{}</description><atom:link href=\"{}\" rel=\"self\" type=\"application/rss+xml\"/><lastBuildDate>{}</lastBuildDate>",
        xml_escape(&feed.display_name),
        xml_escape(&self_url),
        xml_escape(&feed.description),
        xml_escape(&self_url),
        now.to_rfc2822()
    );
    for item in items {
        let content = crate::pdf_processing::normalize_article_heading_html(
            &item.sanitized_html,
            &item.filename,
        );
        let title = crate::pdf_processing::filename_display_title(&item.filename);
        let date = item_date(&item, now).to_rfc2822();
        let download_url = format!(
            "{}/documents/{}/download",
            base_url.trim_end_matches('/'),
            item.id
        );
        xml.push_str(&format!("<item><title>{}</title><link>{}</link><guid isPermaLink=\"false\">{}</guid><pubDate>{}</pubDate><description><![CDATA[{content}]]></description><content:encoded><![CDATA[{content}]]></content:encoded></item>", xml_escape(&title), xml_escape(&download_url), xml_escape(&item.id), xml_escape(&date)));
    }
    xml.push_str("</channel></rss>");
    Ok(xml)
}

pub(crate) async fn download_target(
    pool: &SqlitePool,
    document_id: &str,
    public_only: bool,
) -> Result<url::Url, AppError> {
    let row = if public_only {
        publications::public_download_target(pool, document_id).await
    } else {
        publications::review_download_target(pool, document_id).await
    }
    .map_err(|_| AppError::internal("load_download_target"))?
    .ok_or(AppError::NotFound)?;
    let proxy = crate::proxy::resolve_for_feed(pool, &row.feed_id)
        .await
        .map_err(|_| AppError::Upstream)?;
    let provider = crate::providers::dispatch::Provider::for_source(&row.provider, &row.source_url)
        .map_err(|_| AppError::Upstream)?;
    let files = provider
        .list(&row.source_url, &proxy)
        .await
        .map_err(|_| AppError::Upstream)?;
    let file = files
        .iter()
        .find(|file| file.path == row.source_path)
        .ok_or(AppError::NotFound)?;
    if provider == crate::providers::dispatch::Provider::Fixture {
        match url::Url::parse(&file.public_url) {
            Ok(url) if url.scheme() == "https" && url.host_str() == Some("fixture.invalid") => {
                Ok(url)
            }
            _ => Err(AppError::Upstream),
        }
    } else {
        crate::providers::validate_public_download_url(&file.download_url)
            .await
            .map_err(|_| AppError::Upstream)
    }
}

fn item_date(item: &RssItem, now: DateTime<Utc>) -> DateTime<Utc> {
    if let Some(date) = parse_publication_date(&item.filename)
        .or_else(|| item.publication_date.as_deref().and_then(parse_date))
    {
        return date;
    }
    if let Some(modified) = item.provider_modified_at.as_deref() {
        if let Ok(date) = DateTime::parse_from_rfc3339(modified) {
            return date.with_timezone(&Utc);
        }
        if let Ok(seconds) = modified.parse::<i64>()
            && let Some(date) = Utc.timestamp_opt(seconds, 0).single()
        {
            return date;
        }
    }
    NaiveDateTime::parse_from_str(&item.discovered_at, "%Y-%m-%d %H:%M:%S")
        .ok()
        .map(|date| Utc.from_utc_datetime(&date))
        .unwrap_or(now)
}

pub(crate) fn parse_publication_date(filename: &str) -> Option<DateTime<Utc>> {
    let bytes = filename.as_bytes();
    for start in 0..bytes.len() {
        for (len, fmt) in [(10, "%Y-%m-%d"), (10, "%Y.%m.%d"), (8, "%Y%m%d")] {
            if start + len > bytes.len()
                || !filename.is_char_boundary(start)
                || !filename.is_char_boundary(start + len)
            {
                continue;
            }
            if let Ok(date) = NaiveDate::parse_from_str(&filename[start..start + len], fmt) {
                return date.and_hms_opt(0, 0, 0).map(|d| Utc.from_utc_datetime(&d));
            }
        }
    }
    None
}

pub(crate) fn parse_date(value: &str) -> Option<DateTime<Utc>> {
    DateTime::parse_from_rfc3339(value)
        .ok()
        .map(|d| d.with_timezone(&Utc))
        .or_else(|| {
            NaiveDate::parse_from_str(value, "%Y-%m-%d")
                .ok()
                .and_then(|d| d.and_hms_opt(0, 0, 0))
                .map(|d| Utc.from_utc_datetime(&d))
        })
}

fn xml_escape(value: &str) -> String {
    value
        .replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&apos;")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn publication_date_parser_handles_supported_formats_and_invalid_dates() {
        assert_eq!(
            parse_publication_date("2026-11-06 article.pdf")
                .unwrap()
                .format("%Y-%m-%d")
                .to_string(),
            "2026-11-06"
        );
        assert_eq!(
            parse_publication_date("issue_2026.11.06.pdf")
                .unwrap()
                .format("%Y-%m-%d")
                .to_string(),
            "2026-11-06"
        );
        assert_eq!(
            parse_publication_date("20261106 update.pdf")
                .unwrap()
                .format("%Y-%m-%d")
                .to_string(),
            "2026-11-06"
        );
        assert!(parse_publication_date("2026-02-30.pdf").is_none());
        assert!(parse_publication_date("no-date.pdf").is_none());
        assert!(parse_publication_date("📄2026-11-06.pdf").is_some());
    }

    #[test]
    fn xml_escaping_covers_markup_quotes_and_ampersands() {
        assert_eq!(
            xml_escape("<tag a=\"x\">&'"),
            "&lt;tag a=&quot;x&quot;&gt;&amp;&apos;"
        );
    }
}
