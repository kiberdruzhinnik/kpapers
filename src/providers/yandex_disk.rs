use super::{RemotePdf, ResolvedProviderSource, SourceKind};
use crate::proxy::EffectiveProxy;
use serde::Deserialize;
use url::Url;

const API: &str = "https://cloud-api.yandex.net/v1/disk/public/resources";
type BoxError = Box<dyn std::error::Error + Send + Sync>;

#[derive(Deserialize)]
pub(crate) struct ResourcePage {
    #[serde(rename = "public_url")]
    _public_url: Option<String>,
    #[serde(rename = "_embedded")]
    embedded: Embedded,
}
#[derive(Deserialize)]
pub(crate) struct Embedded {
    total: u64,
    items: Vec<Resource>,
}
#[derive(Deserialize)]
pub(crate) struct Resource {
    #[serde(rename = "type")]
    kind: String,
    path: String,
    name: String,
    size: Option<u64>,
    modified: Option<String>,
    md5: Option<String>,
    resource_id: Option<String>,
    file: Option<String>,
}
#[derive(Deserialize)]
pub(crate) struct DownloadResponse {
    href: String,
}

#[derive(Debug, PartialEq, Eq)]
enum ParsedSource {
    Share { public_url: String },
    Viewer { public_url: String, path: String },
}

enum RootKind {
    Folder,
    File(Resource),
}

pub async fn resolve_source(
    public_url: &str,
    proxy: &EffectiveProxy,
) -> Result<ResolvedProviderSource, BoxError> {
    let source = parse_source_url(public_url)?;
    let client = super::safe_client("yandex", std::time::Duration::from_secs(20), proxy)?;
    match source {
        ParsedSource::Viewer { public_url, path } => {
            let resource: Resource = client
                .get(API)
                .query(&[("public_key", public_url.as_str()), ("path", path.as_str())])
                .send()
                .await?
                .error_for_status()?
                .json()
                .await?;
            validate_resource_pdf(&resource)?;
            let file_url = resource_download_url(&client, &public_url, &resource).await?;
            let pdf = remote_pdf_from_resource(resource, file_url, &public_url)?;
            Ok(ResolvedProviderSource {
                provider: "yandex_disk",
                kind: SourceKind::SinglePdf,
                files: vec![pdf],
            })
        }
        ParsedSource::Share { public_url } => {
            let root: Resource = client
                .get(API)
                .query(&[("public_key", public_url.as_str())])
                .send()
                .await?
                .error_for_status()?
                .json()
                .await?;
            match classify_root_resource(root)? {
                RootKind::Folder => {
                    let files = list_root_pdfs_with_client(&client, &public_url).await?;
                    Ok(ResolvedProviderSource {
                        provider: "yandex_disk",
                        kind: SourceKind::Folder,
                        files,
                    })
                }
                RootKind::File(resource) => {
                    let file_url = resource_download_url(&client, &public_url, &resource).await?;
                    let pdf = remote_pdf_from_resource(resource, file_url, &public_url)?;
                    Ok(ResolvedProviderSource {
                        provider: "yandex_disk",
                        kind: SourceKind::SinglePdf,
                        files: vec![pdf],
                    })
                }
            }
        }
    }
}

pub async fn list_root_pdfs(
    public_url: &str,
    proxy: &EffectiveProxy,
) -> Result<Vec<RemotePdf>, BoxError> {
    if super::validate_source_url(public_url) != Ok("yandex_disk") {
        return Err("unsupported Yandex Disk URL".into());
    }
    let client = super::safe_client("yandex", std::time::Duration::from_secs(20), proxy)?;
    list_root_pdfs_with_client(&client, public_url).await
}

async fn list_root_pdfs_with_client(
    client: &reqwest::Client,
    public_url: &str,
) -> Result<Vec<RemotePdf>, BoxError> {
    let mut offset = 0u64;
    let mut found = Vec::new();
    loop {
        let offset_text = offset.to_string();
        let page: ResourcePage = client
            .get(API)
            .query(&[
                ("public_key", public_url),
                ("path", "/"),
                ("limit", "100"),
                ("offset", offset_text.as_str()),
            ])
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        let count = page.embedded.items.len() as u64;
        for item in page.embedded.items.into_iter().filter(is_root_pdf) {
            let file_url = resource_download_url(client, public_url, &item).await?;
            found.push(remote_pdf_from_resource(item, file_url, public_url)?);
        }
        offset += count;
        if count == 0 || offset >= page.embedded.total {
            break;
        }
    }
    Ok(found)
}

fn parse_source_url(public_url: &str) -> Result<ParsedSource, BoxError> {
    super::validate_extractor_url(public_url, "disk.yandex.ru")?;
    let parsed = Url::parse(public_url)?;
    if parsed.scheme() != "https"
        || parsed.host_str() != Some("disk.yandex.ru")
        || parsed.port_or_known_default() != Some(443)
        || !parsed.username().is_empty()
        || parsed.password().is_some()
        || parsed.fragment().is_some()
    {
        return Err("unsupported Yandex Disk URL".into());
    }
    let segments = parsed
        .path_segments()
        .ok_or("invalid Yandex Disk public link path")?
        .collect::<Vec<_>>();
    let ["d", token] = segments.as_slice() else {
        return Err("invalid Yandex Disk public link path".into());
    };
    if token.is_empty() || *token == "." || *token == ".." {
        return Err("invalid Yandex Disk public link path".into());
    }
    if parsed.query().is_none() {
        return Ok(ParsedSource::Share {
            public_url: public_url.to_owned(),
        });
    }
    let pairs = parsed.query_pairs().collect::<Vec<_>>();
    if pairs.len() != 1 || pairs[0].0 != "path" {
        return Err("unsupported Yandex Disk URL query".into());
    }
    let path = pairs[0].1.to_string();
    validate_viewer_path(&path)?;
    let mut base = parsed.clone();
    base.set_query(None);
    Ok(ParsedSource::Viewer {
        public_url: base.to_string(),
        path,
    })
}

fn validate_viewer_path(path: &str) -> Result<(), BoxError> {
    if !path.starts_with('/')
        || !is_pdf_name(path)
        || path.contains('\\')
        || path.chars().any(char::is_control)
        || path.split('/').any(|part| part == "." || part == "..")
    {
        return Err("Yandex Disk file link does not name a PDF file".into());
    }
    Ok(())
}

fn classify_root_resource(resource: Resource) -> Result<RootKind, BoxError> {
    match resource.kind.as_str() {
        "dir" => Ok(RootKind::Folder),
        "file" => {
            validate_resource_pdf(&resource)?;
            Ok(RootKind::File(resource))
        }
        _ => Err("Yandex Disk link does not resolve to a supported file or folder".into()),
    }
}

async fn resource_download_url(
    client: &reqwest::Client,
    public_url: &str,
    resource: &Resource,
) -> Result<String, BoxError> {
    if let Some(url) = &resource.file {
        return Ok(url.clone());
    }
    let response: DownloadResponse = client
        .get(format!("{API}/download"))
        .query(&[("public_key", public_url), ("path", resource.path.as_str())])
        .send()
        .await?
        .error_for_status()?
        .json()
        .await?;
    Ok(response.href)
}

fn remote_pdf_from_resource(
    resource: Resource,
    file_url: String,
    public_url: &str,
) -> Result<RemotePdf, BoxError> {
    validate_resource_pdf(&resource)?;
    let mut public = Url::parse(public_url)?;
    let public_path = resource
        .path
        .strip_prefix("disk:")
        .unwrap_or(&resource.path);
    public.query_pairs_mut().append_pair("path", public_path);
    let provider_id = resource
        .resource_id
        .clone()
        .unwrap_or_else(|| resource.path.clone());
    let fingerprint = resource
        .md5
        .clone()
        .unwrap_or_else(|| resource.resource_id.clone().unwrap_or_default());
    Ok(RemotePdf {
        provider_id,
        path: resource.path,
        filename: resource.name,
        size: resource.size.unwrap_or(0),
        modified: resource.modified,
        fingerprint,
        download_url: file_url,
        public_url: public.to_string(),
    })
}

fn validate_resource_pdf(resource: &Resource) -> Result<(), BoxError> {
    if resource.kind != "file" || !is_pdf_name(&resource.name) || resource.path.is_empty() {
        return Err("Yandex Disk file link does not name a PDF file".into());
    }
    Ok(())
}

fn is_pdf_name(name: &str) -> bool {
    name.to_ascii_lowercase().ends_with(".pdf")
}

fn is_root_pdf(item: &Resource) -> bool {
    item.kind == "file" && is_pdf_name(&item.name)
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
            public_url: "https://disk.yandex.ru/d/token".into(),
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
    fn parses_share_and_viewer_source_urls() {
        assert_eq!(
            parse_source_url("https://disk.yandex.ru/d/share").unwrap(),
            ParsedSource::Share {
                public_url: "https://disk.yandex.ru/d/share".into()
            }
        );
        assert_eq!(
            parse_source_url("https://disk.yandex.ru/d/share?path=%2Ffolder%2Farticle.pdf")
                .unwrap(),
            ParsedSource::Viewer {
                public_url: "https://disk.yandex.ru/d/share".into(),
                path: "/folder/article.pdf".into(),
            }
        );
    }

    #[test]
    fn rejects_malformed_or_extra_query_yandex_urls() {
        for input in [
            "https://disk.yandex.ru:443/d/token",
            "https://disk.yandex.ru/d/extra/../token",
            "http://disk.yandex.ru/d/share",
            "https://user@disk.yandex.ru/d/share",
            "https://disk.yandex.ru:444/d/share",
            "https://disk.yandex.ru/d/share/extra",
            "https://disk.yandex.ru/d/",
            "https://disk.yandex.ru/d/share?path=/notes.txt",
            "https://disk.yandex.ru/d/share?path=/../article.pdf",
            "https://disk.yandex.ru/d/share?path=/article.pdf&extra=1",
            "https://disk.yandex.ru/d/share?download=1",
            "https://disk.yandex.ru/d/share?path=",
            "https://disk.yandex.ru/d/share#fragment",
            "ftp://disk.yandex.ru/d/share",
        ] {
            assert!(parse_source_url(input).is_err(), "accepted {input}");
        }
    }

    #[test]
    fn classifies_root_file_and_directory_resources() {
        let file: Resource = serde_json::from_str(
            r#"{"type":"file","path":"disk:/article.pdf","name":"article.pdf","size":12,"modified":"2026-11-01T00:00:00Z","md5":"abc","resource_id":"id-1","file":"https://storage.yandex.net/file"}"#,
        )
        .unwrap();
        let file = match classify_root_resource(file).unwrap() {
            RootKind::File(resource) => resource,
            RootKind::Folder => panic!("root file was classified as folder"),
        };
        assert_eq!(file.name, "article.pdf");
        assert_eq!(file.resource_id.as_deref(), Some("id-1"));

        let dir: Resource = serde_json::from_str(
            r#"{"type":"dir","path":"disk:/","name":"disk","_embedded":{"total":0,"items":[]}}"#,
        )
        .unwrap();
        assert!(matches!(
            classify_root_resource(dir).unwrap(),
            RootKind::Folder
        ));
    }

    #[test]
    fn rejects_non_pdf_root_resources_and_missing_path_data() {
        let text: Resource = serde_json::from_str(
            r#"{"type":"file","path":"disk:/notes.txt","name":"notes.txt","file":"https://storage.yandex.net/notes"}"#,
        )
        .unwrap();
        assert!(classify_root_resource(text).is_err());

        let pdf: Resource = serde_json::from_str(
            r#"{"type":"file","path":"disk:/article.pdf","name":"article.pdf","md5":"abc","file":"https://storage.yandex.net/file"}"#,
        )
        .unwrap();
        let remote = remote_pdf_from_resource(
            pdf,
            "https://storage.yandex.net/file".into(),
            "https://disk.yandex.ru/d/share",
        )
        .unwrap();
        assert_eq!(remote.filename, "article.pdf");
        assert_eq!(remote.fingerprint, "abc");

        assert!(
            serde_json::from_str::<Resource>(r#"{"type":"file","name":"article.pdf"}"#).is_err(),
            "resource with missing path was accepted"
        );
    }

    #[test]
    fn resource_page_accepts_optional_metadata_and_ignores_future_fields() {
        let page: ResourcePage = serde_json::from_str(
            r#"{"public_url":"https://disk.yandex.ru/d/token","_embedded":{"total":1,"items":[{"type":"file","path":"disk:/article.pdf","name":"article.pdf","size":12,"modified":"2026-11-01T00:00:00Z","md5":"abc","resource_id":"id-1","file":"https://storage.yandex.net/file"}]},"new_field":true}"#,
        ).unwrap();
        assert_eq!(
            page._public_url.as_deref(),
            Some("https://disk.yandex.ru/d/token")
        );
        assert_eq!(page.embedded.total, 1);
        let item = &page.embedded.items[0];
        assert_eq!(item.kind, "file");
        assert_eq!(item.name, "article.pdf");
        assert_eq!(item.size, Some(12));
        assert_eq!(item.resource_id.as_deref(), Some("id-1"));
    }

    #[test]
    fn root_listing_keeps_direct_pdf_files_and_ignores_directories_and_other_files() {
        let page: ResourcePage = serde_json::from_str(
            r#"{"_embedded":{"total":3,"items":[{"type":"file","path":"disk:/article.pdf","name":"article.pdf","file":"https://storage.yandex.net/article"},{"type":"dir","path":"disk:/nested","name":"nested.pdf"},{"type":"file","path":"disk:/notes.txt","name":"notes.txt","file":"https://storage.yandex.net/notes"}]}}"#,
        )
        .unwrap();
        let filenames = page
            .embedded
            .items
            .iter()
            .filter(|item| is_root_pdf(item))
            .map(|item| item.name.as_str())
            .collect::<Vec<_>>();
        assert_eq!(filenames, ["article.pdf"]);
    }

    #[test]
    fn resource_page_rejects_missing_required_and_malformed_data() {
        assert!(
            serde_json::from_str::<ResourcePage>(
                r#"{"_embedded":{"total":1,"items":[{"type":"file","path":"x"}]}}"#
            )
            .is_err()
        );
        assert!(
            serde_json::from_str::<ResourcePage>(r#"{"_embedded":{"total":"many","items":[]}}"#)
                .is_err()
        );
        assert!(serde_json::from_str::<ResourcePage>("{broken").is_err());
        assert!(
            serde_json::from_str::<DownloadResponse>(r#"{"url":"https://example.com/file"}"#)
                .is_err()
        );
    }

    #[test]
    fn download_response_requires_an_href_string() {
        let response: DownloadResponse =
            serde_json::from_str(r#"{"href":"https://storage.yandex.net/file","trace":7}"#)
                .unwrap();
        assert_eq!(response.href, "https://storage.yandex.net/file");
        assert!(serde_json::from_str::<DownloadResponse>(r#"{"href":null}"#).is_err());
    }
}
