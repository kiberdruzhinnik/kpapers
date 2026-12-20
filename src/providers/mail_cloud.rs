use super::{RemotePdf, ResolvedProviderSource, SourceKind};
use crate::proxy::EffectiveProxy;
use percent_encoding::{NON_ALPHANUMERIC, percent_decode_str, utf8_percent_encode};
use serde::Deserialize;

const API: &str = "https://cloud.mail.ru/api/v2";
type BoxError = Box<dyn std::error::Error + Send + Sync>;

#[derive(Deserialize)]
pub(crate) struct ApiResponse<T> {
    body: T,
}
#[derive(Deserialize)]
pub(crate) struct Folder {
    list: Vec<Entry>,
}
#[derive(Clone, Deserialize)]
pub(crate) struct Entry {
    #[serde(rename = "type")]
    kind: String,
    name: String,
    weblink: String,
    size: Option<u64>,
    mtime: Option<i64>,
    hash: Option<String>,
}
#[derive(Deserialize)]
pub(crate) struct Dispatcher {
    weblink_get: Vec<DispatcherUrl>,
}
#[derive(Deserialize)]
pub(crate) struct DispatcherUrl {
    url: String,
}

#[derive(Debug, PartialEq, Eq)]
enum ParsedSource {
    Folder {
        weblink: String,
    },
    File {
        folder_weblink: String,
        filename: String,
    },
}

pub async fn resolve_source(
    public_url: &str,
    proxy: &EffectiveProxy,
) -> Result<ResolvedProviderSource, BoxError> {
    let source = parse_source_url(public_url)?;
    let client = super::safe_client("mail", std::time::Duration::from_secs(20), proxy)?;
    match source {
        ParsedSource::Folder { weblink } => {
            let (entries, base) = fetch_folder(&client, &weblink).await?;
            let files = entries
                .into_iter()
                .filter(is_root_pdf)
                .map(|entry| entry_to_pdf(entry, &base))
                .collect();
            Ok(ResolvedProviderSource {
                provider: "mail_cloud",
                kind: SourceKind::Folder,
                files,
            })
        }
        ParsedSource::File {
            folder_weblink,
            filename,
        } => {
            let (entries, base) = fetch_folder(&client, &folder_weblink).await?;
            let entry = select_file_entry(entries, &folder_weblink, &filename)?;
            Ok(ResolvedProviderSource {
                provider: "mail_cloud",
                kind: SourceKind::SinglePdf,
                files: vec![entry_to_pdf(entry, &base)],
            })
        }
    }
}

pub async fn list_root_pdfs(
    public_url: &str,
    proxy: &EffectiveProxy,
) -> Result<Vec<RemotePdf>, BoxError> {
    let ParsedSource::Folder { weblink } = parse_source_url(public_url)? else {
        return Err("invalid Mail Cloud public folder path".into());
    };
    let client = super::safe_client("mail", std::time::Duration::from_secs(20), proxy)?;
    let (entries, base) = fetch_folder(&client, &weblink).await?;
    Ok(entries
        .into_iter()
        .filter(is_root_pdf)
        .map(|entry| entry_to_pdf(entry, &base))
        .collect())
}

async fn fetch_folder(
    client: &reqwest::Client,
    weblink: &str,
) -> Result<(Vec<Entry>, String), BoxError> {
    let response: ApiResponse<Folder> = client
        .get(format!("{API}/folder"))
        .query(&[("weblink", weblink), ("folder", "/")])
        .send()
        .await?
        .error_for_status()?
        .json()
        .await?;
    let dispatcher: ApiResponse<Dispatcher> = client
        .get(format!("{API}/dispatcher"))
        .send()
        .await?
        .error_for_status()?
        .json()
        .await?;
    let base = dispatcher
        .body
        .weblink_get
        .first()
        .ok_or("Mail Cloud returned no download dispatcher")?
        .url
        .trim_end_matches('/')
        .to_owned();
    Ok((response.body.list, base))
}

fn parse_source_url(public_url: &str) -> Result<ParsedSource, BoxError> {
    super::validate_extractor_url(public_url, "cloud.mail.ru")?;
    let parsed = url::Url::parse(public_url)?;
    if parsed.scheme() != "https"
        || parsed.host_str() != Some("cloud.mail.ru")
        || parsed.port_or_known_default() != Some(443)
        || !parsed.username().is_empty()
        || parsed.password().is_some()
        || parsed.query().is_some()
        || parsed.fragment().is_some()
    {
        return Err("unsupported Mail Cloud URL".into());
    }
    let raw_path = parsed
        .path()
        .strip_prefix("/public/")
        .ok_or("invalid Mail Cloud public folder path")?;
    let segments = raw_path.split('/').collect::<Vec<_>>();
    match segments.as_slice() {
        [owner, token] => Ok(ParsedSource::Folder {
            weblink: format!("{}/{}", decode_segment(owner)?, decode_segment(token)?),
        }),
        [owner, token, filename] => {
            let folder_weblink = format!("{}/{}", decode_segment(owner)?, decode_segment(token)?);
            let filename = decode_segment(filename)?;
            if !is_pdf_name(&filename) {
                return Err("Mail Cloud file link does not name a PDF file".into());
            }
            Ok(ParsedSource::File {
                folder_weblink,
                filename,
            })
        }
        _ => Err("invalid Mail Cloud public folder path".into()),
    }
}

fn decode_segment(raw: &str) -> Result<String, BoxError> {
    let decoded = percent_decode_str(raw)
        .decode_utf8()
        .map_err(|_| "invalid UTF-8 in Mail Cloud URL path")?;
    let value = decoded.into_owned();
    if value.is_empty()
        || value == "."
        || value == ".."
        || value.contains('/')
        || value.contains('\\')
        || value.chars().any(char::is_control)
    {
        return Err("invalid Mail Cloud URL path segment".into());
    }
    Ok(value)
}

fn select_file_entry(
    entries: Vec<Entry>,
    folder_weblink: &str,
    filename: &str,
) -> Result<Entry, BoxError> {
    let expected_weblink = format!("{folder_weblink}/{filename}");
    entries
        .into_iter()
        .find(|entry| {
            entry.kind == "file" && entry.weblink == expected_weblink && is_pdf_name(&entry.name)
        })
        .ok_or_else(|| "Mail Cloud file link was not found as a PDF in the public folder".into())
}

fn entry_to_pdf(entry: Entry, base: &str) -> RemotePdf {
    let download_url = format!(
        "{}/{}",
        base,
        utf8_percent_encode(&entry.weblink, NON_ALPHANUMERIC)
    );
    let fingerprint = entry
        .hash
        .clone()
        .unwrap_or_else(|| format!("{}:{}", entry.name, entry.size.unwrap_or_default()));
    RemotePdf {
        provider_id: entry.weblink.clone(),
        path: entry.weblink.clone(),
        filename: entry.name,
        size: entry.size.unwrap_or_default(),
        modified: entry.mtime.map(|t| t.to_string()),
        fingerprint,
        download_url,
        public_url: entry.weblink,
    }
}

fn is_pdf_name(name: &str) -> bool {
    name.to_ascii_lowercase().ends_with(".pdf")
}

fn is_root_pdf(entry: &Entry) -> bool {
    entry.kind == "file" && is_pdf_name(&entry.name)
}

pub async fn download(
    pdf: &RemotePdf,
    maximum_bytes: u64,
    proxy: &EffectiveProxy,
) -> Result<Vec<u8>, BoxError> {
    if pdf.size > maximum_bytes {
        return Err("file exceeds configured size limit".into());
    }
    super::download_from_url(&pdf.download_url, maximum_bytes, proxy).await
}

#[cfg(test)]
mod tests {
    use super::*;

    fn entry(kind: &str, name: &str, weblink: &str) -> Entry {
        Entry {
            kind: kind.into(),
            name: name.into(),
            weblink: weblink.into(),
            size: None,
            mtime: None,
            hash: None,
        }
    }

    #[tokio::test]
    async fn download_rejects_private_network_before_request() {
        let pdf = RemotePdf {
            provider_id: "id".into(),
            path: "article.pdf".into(),
            filename: "article.pdf".into(),
            size: 10,
            modified: None,
            fingerprint: "fingerprint".into(),
            download_url: "https://127.0.0.1:1/internal".into(),
            public_url: "https://cloud.mail.ru/public/owner/token".into(),
        };

        let error = download(&pdf, 1024, &EffectiveProxy::Direct)
            .await
            .unwrap_err();
        assert_eq!(
            error.to_string(),
            "download host resolves to a private or non-public address"
        );
    }

    #[test]
    fn parses_folder_and_encoded_file_source_urls() {
        assert_eq!(
            parse_source_url("https://cloud.mail.ru/public/Ytr8/b4fynf4PP").unwrap(),
            ParsedSource::Folder {
                weblink: "Ytr8/b4fynf4PP".into()
            }
        );
        assert_eq!(
            parse_source_url(
                "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/2026-11-06%20%5Bskladchik.org%5D.pdf"
            )
            .unwrap(),
            ParsedSource::File {
                folder_weblink: "Ytr8/b4fynf4PP".into(),
                filename: "2026-11-06 [skladchik.org].pdf".into(),
            }
        );
    }

    #[test]
    fn rejects_malformed_or_unsupported_mail_cloud_urls() {
        for input in [
            "https://cloud.mail.ru:443/public/owner/token/article.pdf",
            "https://cloud.mail.ru/public/owner/token/extra/%2e%2e/article.pdf",
            "https://cloud.mail.ru/public/owner/token/./article.pdf",
            "https://cloud.mail.ru/public/Ytr8",
            "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/notes.txt",
            "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/a%2Fb.pdf",
            "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/%2e%2e",
            "https://cloud.mail.ru/public/Ytr8/b4fynf4PP/extra/file.pdf",
            "http://cloud.mail.ru/public/a/b",
            "https://cloud.mail.ru/public/a/b?download=1",
            "https://cloud.mail.ru/public/a/b/file.pdf#x",
            "https://example.com/public/a/b/file.pdf",
        ] {
            assert!(parse_source_url(input).is_err(), "accepted {input}");
        }
    }

    #[test]
    fn selects_exact_matching_file_entry_for_encoded_names() {
        let filename = "2026-11-06 [skladchik.org].pdf";
        let entries = vec![
            entry(
                "file",
                filename,
                "Ytr8/b4fynf4PP/2026-11-06 [skladchik.org].pdf",
            ),
            entry("file", "other.pdf", "Ytr8/b4fynf4PP/other.pdf"),
        ];
        let selected = select_file_entry(entries, "Ytr8/b4fynf4PP", filename).unwrap();
        assert_eq!(selected.name, filename);
        assert_eq!(
            selected.weblink,
            "Ytr8/b4fynf4PP/2026-11-06 [skladchik.org].pdf"
        );
    }

    #[test]
    fn rejects_missing_or_non_pdf_file_entries() {
        let entries = vec![
            entry("file", "article.pdf", "owner/token/article.pdf"),
            entry("dir", "nested.pdf", "owner/token/nested.pdf"),
            entry("file", "notes.txt", "owner/token/notes.txt"),
        ];
        assert!(select_file_entry(entries.clone(), "owner/token", "missing.pdf").is_err());
        assert!(
            select_file_entry(entries.clone(), "owner/token", "nested.pdf").is_err(),
            "directory named like a PDF was accepted"
        );
        assert!(
            select_file_entry(entries, "owner/token", "notes.txt").is_err(),
            "non-PDF file was accepted"
        );
    }

    #[test]
    fn folder_payload_accepts_optional_metadata_and_ignores_unknown_fields() {
        let response: ApiResponse<Folder> = serde_json::from_str(
            r#"{"body":{"list":[{"type":"file","name":"article.pdf","weblink":"owner/file.pdf","size":25,"mtime":1793400000,"hash":"sha256"}],"next_cursor":"ignored"},"request_id":"123"}"#,
        )
        .unwrap();
        assert_eq!(response.body.list.len(), 1);
        let entry = &response.body.list[0];
        assert_eq!(entry.kind, "file");
        assert_eq!(entry.name, "article.pdf");
        assert_eq!(entry.size, Some(25));
        assert_eq!(entry.hash.as_deref(), Some("sha256"));

        let minimal: ApiResponse<Folder> = serde_json::from_str(
            r#"{"body":{"list":[{"type":"file","name":"x.pdf","weblink":"x"}]}}"#,
        )
        .unwrap();
        assert_eq!(minimal.body.list[0].size, None);
        assert_eq!(minimal.body.list[0].mtime, None);
        assert_eq!(minimal.body.list[0].hash, None);
    }

    #[test]
    fn root_listing_keeps_direct_pdf_files_and_ignores_directories_and_other_files() {
        let response: ApiResponse<Folder> = serde_json::from_str(
            r#"{"body":{"list":[{"type":"file","name":"article.pdf","weblink":"root/article.pdf"},{"type":"dir","name":"nested.pdf","weblink":"root/nested"},{"type":"file","name":"notes.txt","weblink":"root/notes.txt"}]}}"#,
        )
        .unwrap();
        let filenames = response
            .body
            .list
            .iter()
            .filter(|entry| is_root_pdf(entry))
            .map(|entry| entry.name.as_str())
            .collect::<Vec<_>>();
        assert_eq!(filenames, ["article.pdf"]);
    }

    #[test]
    fn folder_and_dispatcher_payloads_reject_malformed_or_missing_required_fields() {
        assert!(serde_json::from_str::<ApiResponse<Folder>>(r#"{"body":{}}"#).is_err());
        assert!(
            serde_json::from_str::<ApiResponse<Folder>>(
                r#"{"body":{"list":[{"type":"file","name":"x.pdf"}]}}"#
            )
            .is_err()
        );
        assert!(serde_json::from_str::<ApiResponse<Folder>>("{bad json").is_err());
        assert!(
            serde_json::from_str::<ApiResponse<Dispatcher>>(r#"{"body":{"weblink_get":[]}}"#)
                .is_ok()
        );
        assert!(
            serde_json::from_str::<ApiResponse<Dispatcher>>(
                r#"{"body":{"weblink_get":[{"url":false}]}}"#
            )
            .is_err()
        );
        assert!(serde_json::from_str::<ApiResponse<Dispatcher>>(r#"{"body":{}}"#).is_err());
    }
}
