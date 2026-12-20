#![cfg_attr(test, allow(clippy::unwrap_used, clippy::expect_used, clippy::panic))]

use kpapers_api::{pdf_processing, providers, proxy};
use sha2::{Digest, Sha256};
use std::{
    env,
    path::{Path, PathBuf},
    process::ExitCode,
};

const DEFAULT_MAX_PDF_BYTES: usize = 25 * 1024 * 1024;
const USAGE: &str = concat!(
    "Usage: kpapers-extract <SOURCE> <OUTPUT>\n",
    "Sources:\n",
    "  https://cloud.mail.ru/public/<owner>/<token>                Mail Cloud public folder\n",
    "  https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf> Mail Cloud PDF file\n",
    "  https://disk.yandex.ru/d/<token>                             Yandex Disk public folder or PDF file\n",
    "  https://disk.yandex.ru/d/<token>?path=/.../<filename.pdf>    Yandex Disk PDF file in a public folder\n",
    "  /path/to/article.pdf                                         Local PDF file\n",
    "Output:\n",
    "  For folder links, OUTPUT is a directory: one Markdown file is written per PDF.\n",
    "  For provider PDF file links and local PDF files, OUTPUT is the exact Markdown file path."
);

#[derive(Debug, PartialEq, Eq)]
struct CliArgs {
    source: String,
    output: PathBuf,
}

#[derive(Debug, PartialEq, Eq)]
enum InputKind {
    Provider,
    Local,
}

#[derive(Debug)]
struct FileResult {
    source_name: String,
    output_name: Option<String>,
    error: Option<String>,
}

fn parse_args(args: &[String]) -> Result<Option<CliArgs>, String> {
    if args == ["--help"] || args == ["-h"] {
        return Ok(None);
    }
    if args.len() != 2 {
        return Err(USAGE.to_owned());
    }
    Ok(Some(CliArgs {
        source: args[0].clone(),
        output: PathBuf::from(&args[1]),
    }))
}

#[tokio::main]
async fn main() -> ExitCode {
    match parse_args(&env::args().skip(1).collect::<Vec<_>>()) {
        Ok(None) => {
            println!("{USAGE}");
            ExitCode::SUCCESS
        }
        Err(error) => {
            eprintln!("kpapers-extract: {error}");
            ExitCode::FAILURE
        }
        Ok(Some(args)) => match run(args).await {
            Ok(failed) => exit_code(failed),
            Err(error) => {
                eprintln!("kpapers-extract: {}", safe_error_text(&error));
                ExitCode::FAILURE
            }
        },
    }
}

async fn run(args: CliArgs) -> Result<bool, String> {
    match classify_input(&args.source) {
        InputKind::Provider => run_provider_source(&args).await,
        InputKind::Local => run_local_source(&args).await,
    }
}

fn classify_input(source: &str) -> InputKind {
    if source.starts_with("fixture:") || has_url_scheme(source) {
        InputKind::Provider
    } else {
        InputKind::Local
    }
}

fn has_url_scheme(source: &str) -> bool {
    let Some((scheme, _)) = source.split_once("://") else {
        return false;
    };
    let mut chars = scheme.chars();
    chars.next().is_some_and(|ch| ch.is_ascii_alphabetic())
        && chars.all(|ch| ch.is_ascii_alphanumeric() || matches!(ch, '+' | '-' | '.'))
}

async fn run_provider_source(args: &CliArgs) -> Result<bool, String> {
    proxy::validate_environment().map_err(|error| error.to_string())?;
    let proxy = configured_proxy()?;
    let maximum_bytes = maximum_pdf_bytes();
    let resolved = resolve_provider_source(&args.source, &proxy).await?;
    match resolved.kind {
        providers::SourceKind::Folder => {
            process_folder_source(
                resolved.files,
                &args.output,
                resolved.provider,
                &proxy,
                maximum_bytes,
            )
            .await
        }
        providers::SourceKind::SinglePdf => {
            process_provider_single_pdf(resolved, &args.output, &proxy, maximum_bytes).await
        }
    }
}

async fn resolve_provider_source(
    source: &str,
    proxy: &proxy::EffectiveProxy,
) -> Result<providers::ResolvedProviderSource, String> {
    providers::resolve_extractor_source(source, proxy)
        .await
        .map_err(|error| {
            format!(
                "source resolution failed: {}",
                safe_error_text(&proxy.redact_text(&error.to_string()))
            )
        })
}

async fn process_folder_source(
    files: Vec<providers::RemotePdf>,
    output_dir: &Path,
    provider: &'static str,
    proxy: &proxy::EffectiveProxy,
    maximum_bytes: usize,
) -> Result<bool, String> {
    ensure_output_directory(output_dir).await?;
    if files.is_empty() {
        println!("No direct PDF files found.");
        println!("Processed 0 PDF files; 0 failed.");
        return Ok(false);
    }
    let owned_proxy: proxy::EffectiveProxy = proxy.clone();
    let file_results = process_files(&files, output_dir, maximum_bytes as u64, |file| {
        let proxy = owned_proxy.clone();
        async move { download_provider_pdf(provider, &file, maximum_bytes as u64, &proxy).await }
    })
    .await;
    Ok(report_results(&file_results))
}

async fn process_provider_single_pdf(
    resolved: providers::ResolvedProviderSource,
    output_path: &Path,
    proxy: &proxy::EffectiveProxy,
    maximum_bytes: usize,
) -> Result<bool, String> {
    if resolved.files.len() != 1 {
        return Err("single-PDF source did not resolve exactly one PDF file".into());
    }
    let file = resolved
        .files
        .into_iter()
        .next()
        .ok_or_else(|| "single-PDF source resolved no PDF files".to_owned())?;
    let provider = resolved.provider;
    let filename = file.filename.clone();
    let owned_proxy: proxy::EffectiveProxy = proxy.clone();
    let result = process_single_pdf(
        &filename,
        output_path,
        maximum_bytes as u64,
        move || async move {
            download_provider_pdf(provider, &file, maximum_bytes as u64, &owned_proxy).await
        },
    )
    .await;
    Ok(report_results(std::slice::from_ref(&result)))
}

async fn run_local_source(args: &CliArgs) -> Result<bool, String> {
    let maximum_bytes = maximum_pdf_bytes();
    let (filename, bytes) = read_local_pdf(Path::new(&args.source), maximum_bytes as u64).await?;
    let result = process_single_pdf(
        &filename,
        &args.output,
        maximum_bytes as u64,
        move || async move { Ok::<Vec<u8>, String>(bytes) },
    )
    .await;
    Ok(report_results(std::slice::from_ref(&result)))
}

async fn read_local_pdf(path: &Path, maximum_bytes: u64) -> Result<(String, Vec<u8>), String> {
    let metadata = tokio::fs::metadata(path)
        .await
        .map_err(|error| format!("could not read local PDF {}: {error}", path.display()))?;
    if !metadata.is_file() {
        return Err(format!(
            "local input path is not a regular file: {}",
            path.display()
        ));
    }
    let filename = local_pdf_filename(path)?;
    if metadata.len() > maximum_bytes {
        return Err(local_size_limit_error(maximum_bytes));
    }
    let bytes = tokio::fs::read(path)
        .await
        .map_err(|error| format!("could not read local PDF {}: {error}", path.display()))?;
    if bytes.len() as u64 > maximum_bytes {
        return Err(local_size_limit_error(maximum_bytes));
    }
    Ok((filename, bytes))
}

fn local_pdf_filename(path: &Path) -> Result<String, String> {
    let is_pdf = path
        .extension()
        .and_then(|extension| extension.to_str())
        .is_some_and(|extension| extension.eq_ignore_ascii_case("pdf"));
    if !is_pdf {
        return Err(format!(
            "local input file must have a .pdf extension: {}",
            path.display()
        ));
    }
    path.file_name()
        .map(|name| name.to_string_lossy().into_owned())
        .ok_or_else(|| "local input path has no filename".to_owned())
}

fn local_size_limit_error(maximum_bytes: u64) -> String {
    format!("local PDF exceeds configured size limit of {maximum_bytes} bytes")
}

async fn download_provider_pdf(
    provider: &str,
    file: &providers::RemotePdf,
    maximum_bytes: u64,
    proxy: &proxy::EffectiveProxy,
) -> Result<Vec<u8>, String> {
    match provider {
        "fixture" => providers::local_fixtures::download(file, maximum_bytes)
            .await
            .map_err(|error| provider_download_error(&error, proxy)),
        "mail_cloud" => providers::mail_cloud::download(file, maximum_bytes, proxy)
            .await
            .map_err(|error| provider_download_error(&error.to_string(), proxy)),
        "yandex_disk" => providers::yandex_disk::download(file, maximum_bytes, proxy)
            .await
            .map_err(|error| provider_download_error(&error.to_string(), proxy)),
        _ => Err("unsupported provider".into()),
    }
}

fn provider_download_error(error: &str, proxy: &proxy::EffectiveProxy) -> String {
    safe_error_text(&proxy.redact_text(error))
}

async fn process_single_pdf<F, Fut>(
    filename: &str,
    output_path: &Path,
    maximum_bytes: u64,
    load: F,
) -> FileResult
where
    F: FnOnce() -> Fut,
    Fut: std::future::Future<Output = Result<Vec<u8>, String>>,
{
    let output_name = safe_display_name(&output_path.display().to_string());
    let result = async {
        let bytes = load().await?;
        let markdown = extract_cleaned_markdown(filename, &bytes, maximum_bytes as usize)?;
        ensure_output_parent(output_path).await?;
        write_single_markdown(output_path, markdown).await
    }
    .await;
    match result {
        Ok(()) => FileResult {
            source_name: safe_display_name(filename),
            output_name: Some(output_name),
            error: None,
        },
        Err(error) => FileResult {
            source_name: safe_display_name(filename),
            output_name: None,
            error: Some(safe_error_text(&error)),
        },
    }
}

fn extract_cleaned_markdown(
    filename: &str,
    bytes: &[u8],
    maximum_bytes: usize,
) -> Result<String, String> {
    let mut extracted = pdf_processing::extract_pdf(bytes, maximum_bytes)?;
    pdf_processing::repair_sponsr_title_from_filename(filename, &mut extracted);
    pdf_processing::remove_snmi_publication_timestamp(filename, &mut extracted);
    Ok(extracted.markdown)
}

fn configured_proxy() -> Result<proxy::EffectiveProxy, String> {
    match env::var("KPAPERS_PROXY_URL") {
        Ok(value) if !value.trim().is_empty() => proxy::ProxyUrl::parse(&value)
            .map(proxy::EffectiveProxy::Proxy)
            .map_err(|error| error.to_string()),
        Ok(_) | Err(env::VarError::NotPresent) => Ok(proxy::EffectiveProxy::Direct),
        Err(env::VarError::NotUnicode(_)) => Err("proxy URL must be valid UTF-8".into()),
    }
}

fn maximum_pdf_bytes() -> usize {
    env::var("MAX_PDF_BYTES")
        .ok()
        .and_then(|value| value.parse::<usize>().ok())
        .filter(|value| *value > 0)
        .unwrap_or(DEFAULT_MAX_PDF_BYTES)
}

fn exit_code(failed: bool) -> ExitCode {
    if failed {
        ExitCode::FAILURE
    } else {
        ExitCode::SUCCESS
    }
}

async fn ensure_output_directory(output_dir: &Path) -> Result<(), String> {
    tokio::fs::create_dir_all(output_dir)
        .await
        .map_err(|error| format!("could not create output directory: {error}"))
}

async fn ensure_output_parent(output_path: &Path) -> Result<(), String> {
    if let Some(parent) = output_path
        .parent()
        .filter(|parent| !parent.as_os_str().is_empty())
    {
        tokio::fs::create_dir_all(parent)
            .await
            .map_err(|error| format!("could not create output directory: {error}"))?;
    }
    Ok(())
}

async fn write_single_markdown(output_path: &Path, markdown: String) -> Result<(), String> {
    use std::io::Write;

    let output_path = output_path.to_owned();
    tokio::task::spawn_blocking(move || {
        let temporary =
            output_path.with_file_name(format!(".kpapers-{}.tmp", uuid::Uuid::new_v4()));
        let mut file = std::fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .open(&temporary)?;
        let written = file
            .write_all(markdown.as_bytes())
            .and_then(|()| file.flush());
        drop(file);
        let result = written.and_then(|()| std::fs::rename(&temporary, &output_path));
        if result.is_err() {
            let _ = std::fs::remove_file(temporary);
        }
        result
    })
    .await
    .map_err(|error| format!("could not complete Markdown write: {error}"))?
    .map_err(|error| format!("could not write Markdown output: {error}"))
}

async fn write_markdown_output(output_path: &Path, markdown: String) -> Result<(), String> {
    tokio::fs::write(output_path, markdown)
        .await
        .map_err(|error| format!("could not write Markdown output: {error}"))
}

fn completion_summary(total: usize, successes: usize, failures: usize) -> String {
    format!("Processed {total} PDF files; {successes} succeeded, {failures} failed.")
}

fn file_failure_message(result: &FileResult) -> Option<String> {
    result
        .error
        .as_ref()
        .map(|error| format!("Failed {}: {error}", result.source_name))
}

fn safe_display_name(filename: &str) -> String {
    filename
        .chars()
        .map(|ch| if ch.is_control() { '\u{fffd}' } else { ch })
        .collect()
}

fn report_results(file_results: &[FileResult]) -> bool {
    let mut successes = 0;
    let mut failures = 0;
    for result in file_results {
        if let Some(message) = file_failure_message(result) {
            failures += 1;
            eprintln!("{message}");
        } else if let Some(output_name) = result.output_name.as_deref() {
            successes += 1;
            println!("Wrote {} -> {output_name}", result.source_name);
        } else {
            failures += 1;
            eprintln!(
                "Failed {}: extraction produced no output filename",
                result.source_name
            );
        }
    }
    println!(
        "{}",
        completion_summary(successes + failures, successes, failures)
    );
    failures > 0
}

async fn process_files<F, Fut>(
    files: &[providers::RemotePdf],
    output_dir: &Path,
    maximum_bytes: u64,
    download: F,
) -> Vec<FileResult>
where
    F: Fn(providers::RemotePdf) -> Fut,
    Fut: std::future::Future<Output = Result<Vec<u8>, String>>,
{
    let output_names = output_names(files);
    let mut results = Vec::with_capacity(files.len());
    for (file, output_name) in files.iter().cloned().zip(output_names) {
        let result = async {
            let bytes = download(file.clone()).await?;
            let markdown =
                extract_cleaned_markdown(&file.filename, &bytes, maximum_bytes as usize)?;
            write_markdown_output(&output_dir.join(&output_name), markdown).await
        }
        .await;
        results.push(match result {
            Ok(()) => FileResult {
                source_name: safe_display_name(&file.filename),
                output_name: Some(output_name),
                error: None,
            },
            Err(error) => FileResult {
                source_name: safe_display_name(&file.filename),
                output_name: None,
                error: Some(safe_error_text(&error)),
            },
        });
    }
    results
}

fn output_names(files: &[providers::RemotePdf]) -> Vec<String> {
    let stems = files
        .iter()
        .map(|file| safe_stem(&file.filename))
        .collect::<Vec<_>>();
    let mut counts = std::collections::HashMap::<String, usize>::new();
    for stem in &stems {
        *counts.entry(stem.to_lowercase()).or_default() += 1;
    }

    let mut used = std::collections::HashSet::new();
    files
        .iter()
        .zip(stems)
        .enumerate()
        .map(|(index, (file, stem))| {
            let mut name = if counts[&stem.to_lowercase()] > 1 {
                let digest = Sha256::digest(format!("{}\0{}", file.provider_id, file.path));
                format!(
                    "{stem}-{:02x}{:02x}{:02x}{:02x}.md",
                    digest[0], digest[1], digest[2], digest[3]
                )
            } else {
                format!("{stem}.md")
            };
            if !used.insert(name.to_lowercase()) {
                let digest = Sha256::digest(format!("{}\0{}", file.provider_id, file.path));
                let suffix = format!(
                    "{:02x}{:02x}{:02x}{:02x}",
                    digest[0], digest[1], digest[2], digest[3]
                );
                let mut disambiguator = index;
                loop {
                    name = format!("{stem}-{suffix}-{disambiguator}.md");
                    if used.insert(name.to_lowercase()) {
                        break;
                    }
                    disambiguator += 1;
                }
            }
            name
        })
        .collect()
}

fn safe_stem(filename: &str) -> String {
    let stem = filename
        .rsplit_once('.')
        .filter(|(_, extension)| extension.eq_ignore_ascii_case("pdf"))
        .map(|(stem, _)| stem)
        .unwrap_or(filename);
    let sanitized = stem
        .chars()
        .map(|ch| {
            if ch.is_control() || matches!(ch, '/' | '\\' | ':' | '*' | '?' | '"' | '<' | '>' | '|')
            {
                '_'
            } else {
                ch
            }
        })
        .collect::<String>();
    let sanitized = sanitized.trim().trim_matches('.').trim().to_owned();
    if sanitized.is_empty() || sanitized == "." || sanitized == ".." {
        "document".into()
    } else {
        sanitized
    }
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
mod tests {
    use super::*;

    fn remote_pdf(filename: &str, provider_id: &str) -> providers::RemotePdf {
        providers::RemotePdf {
            provider_id: provider_id.into(),
            path: filename.into(),
            filename: filename.into(),
            size: 0,
            modified: None,
            fingerprint: String::new(),
            download_url: String::new(),
            public_url: String::new(),
        }
    }

    fn temporary_directory() -> PathBuf {
        env::temp_dir().join(format!("kpapers-extract-test-{}", uuid::Uuid::new_v4()))
    }

    fn sample_pdf() -> Vec<u8> {
        include_bytes!("../../fuzz/corpus/pdf_bytes/article-alpha.pdf").to_vec()
    }

    fn write_temp_file(directory: &Path, name: &str, bytes: &[u8]) -> PathBuf {
        std::fs::create_dir_all(directory).unwrap();
        let path = directory.join(name);
        std::fs::write(&path, bytes).unwrap();
        path
    }

    struct EnvGuard {
        key: &'static str,
        previous: Option<std::ffi::OsString>,
    }

    impl EnvGuard {
        fn set(key: &'static str, value: &str) -> Self {
            let previous = env::var_os(key);
            // SAFETY: this test is the only user of the proxy environment variable
            // in the unit suite and restores it on drop.
            unsafe { env::set_var(key, value) };
            Self { key, previous }
        }
    }

    impl Drop for EnvGuard {
        fn drop(&mut self) {
            // SAFETY: restoring the value saved before EnvGuard::set.
            unsafe {
                match &self.previous {
                    Some(value) => env::set_var(self.key, value),
                    None => env::remove_var(self.key),
                }
            }
        }
    }

    #[test]
    fn parses_two_positional_arguments_and_help() {
        let args = vec!["https://disk.yandex.ru/d/token".into(), "out".into()];
        assert_eq!(
            parse_args(&args).unwrap(),
            Some(CliArgs {
                source: args[0].clone(),
                output: PathBuf::from("out"),
            })
        );
        assert!(parse_args(&[]).is_err());
        assert!(parse_args(&["url".into()]).is_err());
        assert!(parse_args(&["url".into(), "out".into(), "extra".into()]).is_err());
        assert_eq!(parse_args(&["--help".into()]).unwrap(), None);
        assert_eq!(parse_args(&["-h".into()]).unwrap(), None);
    }

    #[test]
    fn usage_documents_input_forms_and_output_modes() {
        for expected in [
            "Usage: kpapers-extract <SOURCE> <OUTPUT>",
            "https://cloud.mail.ru/public/<owner>/<token>",
            "https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf>",
            "https://disk.yandex.ru/d/<token>",
            "?path=/.../<filename.pdf>",
            "/path/to/article.pdf",
            "folder links",
            "exact Markdown file path",
        ] {
            assert!(USAGE.contains(expected), "usage missing {expected:?}");
        }
    }

    #[test]
    fn classifies_provider_urls_versus_local_paths() {
        for source in [
            "https://disk.yandex.ru/d/token",
            "https://cloud.mail.ru/public/owner/token/article.pdf",
            "http://example.com/article.pdf",
            "fixture:folder",
        ] {
            assert_eq!(classify_input(source), InputKind::Provider, "{source}");
        }
        for source in [
            "article.pdf",
            "./article.pdf",
            "/tmp/article.pdf",
            "folder/a.pdf",
            "/tmp/a://b.pdf",
        ] {
            assert_eq!(classify_input(source), InputKind::Local, "{source}");
        }
    }

    #[tokio::test]
    async fn extracts_local_pdf_to_exact_output_path_with_missing_parents() {
        let root = temporary_directory();
        let source = write_temp_file(&root.join("input"), "article-alpha.pdf", &sample_pdf());
        let output = root.join("output/nested/article.md");
        let failed = run(CliArgs {
            source: source.display().to_string(),
            output: output.clone(),
        })
        .await
        .unwrap();
        assert!(!failed);
        assert_eq!(exit_code(failed), ExitCode::SUCCESS);
        let markdown = tokio::fs::read_to_string(&output).await.unwrap();
        assert!(!markdown.trim().is_empty());
        assert_eq!(
            std::fs::read_dir(output.parent().unwrap()).unwrap().count(),
            1
        );
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn local_pdf_ignores_malformed_proxy_environment() {
        let root = temporary_directory();
        let source = write_temp_file(&root.join("input"), "article-alpha.pdf", &sample_pdf());
        let output = root.join("output.md");
        let guard = EnvGuard::set("KPAPERS_PROXY_URL", "not a valid proxy URL");
        let failed = run(CliArgs {
            source: source.display().to_string(),
            output: output.clone(),
        })
        .await
        .unwrap();
        assert!(!failed);
        assert!(
            !tokio::fs::read_to_string(&output)
                .await
                .unwrap()
                .trim()
                .is_empty()
        );
        drop(guard);
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn validates_local_pdf_paths_extensions_and_size_limits() {
        let root = temporary_directory();
        std::fs::create_dir_all(root.join("folder.pdf")).unwrap();
        write_temp_file(&root, "notes.txt", b"%PDF-1");
        let oversized = write_temp_file(&root, "large.pdf", b"%PDF-0123456789");
        let small = write_temp_file(&root, "small.pdf", b"%PDF");

        let missing = read_local_pdf(&root.join("missing.pdf"), 1024)
            .await
            .unwrap_err();
        assert!(missing.contains("could not read local PDF"), "{missing}");
        let directory = read_local_pdf(&root.join("folder.pdf"), 1024)
            .await
            .unwrap_err();
        assert!(directory.contains("not a regular file"), "{directory}");
        let extension = read_local_pdf(&root.join("notes.txt"), 1024)
            .await
            .unwrap_err();
        assert!(extension.contains(".pdf"), "{extension}");
        let size = read_local_pdf(&oversized, 8).await.unwrap_err();
        assert!(size.contains("size limit"), "{size}");
        let (filename, bytes) = read_local_pdf(&small, 4).await.unwrap();
        assert_eq!(filename, "small.pdf");
        assert_eq!(bytes, b"%PDF");
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn local_extraction_failure_writes_no_output_and_reports_failure() {
        let root = temporary_directory();
        let source = write_temp_file(&root.join("input"), "broken.pdf", b"not a pdf");
        let output = root.join("nested/result.md");
        let failed = run(CliArgs {
            source: source.display().to_string(),
            output: output.clone(),
        })
        .await
        .unwrap();
        assert!(failed);
        assert_eq!(exit_code(failed), ExitCode::FAILURE);
        assert!(!output.exists());
        assert!(!root.join("nested").exists());
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn single_output_handles_existing_directory_and_unwritable_parent() {
        let root = temporary_directory();
        std::fs::create_dir_all(&root).unwrap();
        let pdf = sample_pdf();

        let existing_dir = root.join("existing.md");
        std::fs::create_dir_all(&existing_dir).unwrap();
        let result = process_single_pdf(
            "article-alpha.pdf",
            &existing_dir,
            DEFAULT_MAX_PDF_BYTES as u64,
            move || async move { Ok::<Vec<u8>, String>(pdf) },
        )
        .await;
        let error = result.error.as_deref().unwrap();
        assert!(error.contains("could not write Markdown output"), "{error}");
        assert!(existing_dir.is_dir());
        assert_eq!(std::fs::read_dir(&root).unwrap().count(), 1);
        assert_eq!(
            exit_code(report_results(std::slice::from_ref(&result))),
            ExitCode::FAILURE
        );

        let blocker = root.join("blocked");
        std::fs::write(&blocker, b"not a dir").unwrap();
        let output = blocker.join("nested/out.md");
        let result = process_single_pdf(
            "article-alpha.pdf",
            &output,
            DEFAULT_MAX_PDF_BYTES as u64,
            move || async move { Ok::<Vec<u8>, String>(sample_pdf()) },
        )
        .await;
        let error = result.error.as_deref().unwrap();
        assert!(
            error.contains("could not create output directory"),
            "{error}"
        );
        assert!(!output.exists());
        assert_eq!(
            exit_code(report_results(std::slice::from_ref(&result))),
            ExitCode::FAILURE
        );
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn failed_single_extraction_keeps_existing_output_and_creates_no_new_file() {
        let root = temporary_directory();
        std::fs::create_dir_all(&root).unwrap();

        let new_output = root.join("new/nested/article.md");
        let result = process_single_pdf("article.pdf", &new_output, 1024, || async {
            Ok::<Vec<u8>, String>(b"not a pdf".to_vec())
        })
        .await;
        let error = result.error.as_deref().unwrap();
        assert!(error.contains("not a PDF"), "{error}");
        assert!(!new_output.exists());
        assert!(!root.join("new").exists());

        let existing = root.join("existing.md");
        std::fs::write(&existing, b"keep").unwrap();
        let result = process_single_pdf("article.pdf", &existing, 1024, || async {
            Ok::<Vec<u8>, String>(b"not a pdf".to_vec())
        })
        .await;
        assert!(result.error.is_some());
        assert_eq!(std::fs::read_to_string(&existing).unwrap(), "keep");
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn single_pdf_writes_exact_output_and_replaces_existing_file() {
        let root = temporary_directory();
        let output = root.join("nested/article.md");
        let result = process_single_pdf(
            "article-alpha.pdf",
            &output,
            DEFAULT_MAX_PDF_BYTES as u64,
            move || async move { Ok::<Vec<u8>, String>(sample_pdf()) },
        )
        .await;
        assert!(result.error.is_none());
        let expected_output = output.display().to_string();
        assert_eq!(
            result.output_name.as_deref(),
            Some(expected_output.as_str())
        );
        assert!(!report_results(std::slice::from_ref(&result)));
        let first = std::fs::read_to_string(&output).unwrap();
        assert!(!first.trim().is_empty());

        std::fs::write(&output, b"old").unwrap();
        let result = process_single_pdf(
            "article-alpha.pdf",
            &output,
            DEFAULT_MAX_PDF_BYTES as u64,
            move || async move { Ok::<Vec<u8>, String>(sample_pdf()) },
        )
        .await;
        assert!(result.error.is_none());
        let second = std::fs::read_to_string(&output).unwrap();
        assert!(!second.trim().is_empty());
        assert_ne!(second, "old");
        let _ = std::fs::remove_dir_all(root);
    }

    #[tokio::test]
    async fn folder_processing_writes_directory_outputs_for_one_and_multiple_pdfs() {
        let good_pdf = sample_pdf();
        for files in [
            vec![remote_pdf("article-alpha.pdf", "one")],
            vec![
                remote_pdf("article-alpha.pdf", "one"),
                remote_pdf("article-beta.pdf", "two"),
            ],
        ] {
            let root = temporary_directory();
            let output_dir = root.join("output");
            tokio::fs::create_dir_all(&output_dir).await.unwrap();
            let expected_count = files.len();
            let results = process_files(&files, &output_dir, DEFAULT_MAX_PDF_BYTES as u64, {
                let good_pdf = good_pdf.clone();
                move |_| {
                    let good_pdf = good_pdf.clone();
                    async move { Ok(good_pdf) }
                }
            })
            .await;
            assert_eq!(results.len(), expected_count);
            assert!(results.iter().all(|result| result.error.is_none()));
            assert_eq!(results[0].output_name.as_deref(), Some("article-alpha.md"));
            assert_eq!(
                std::fs::read_dir(&output_dir).unwrap().count(),
                expected_count
            );
            for result in &results {
                let name = result.output_name.as_deref().unwrap();
                assert!(output_dir.join(name).is_file());
            }
            let _ = std::fs::remove_dir_all(root);
        }
    }

    #[test]
    fn sanitizes_output_names_and_resolves_collisions_deterministically() {
        let files = vec![
            remote_pdf("../study.pdf", "provider-a"),
            remote_pdf("..\\study.pdf", "provider-b"),
            remote_pdf("...pdf", "provider-c"),
        ];
        let first = output_names(&files);
        assert_eq!(first, output_names(&files));
        assert_eq!(first.len(), 3);
        assert_ne!(first[0], first[1]);
        assert!(
            first.iter().all(|name| {
                !name.contains('/') && !name.contains('\\') && !name.starts_with('.')
            })
        );
        assert!(
            first
                .iter()
                .all(|name| Path::new(name).components().count() == 1)
        );
    }

    #[tokio::test]
    async fn creates_missing_output_directories_and_continues_after_file_failures() {
        let output_dir = temporary_directory().join("nested/output");
        ensure_output_directory(&output_dir).await.unwrap();
        assert!(output_dir.is_dir());
        let files = vec![
            remote_pdf("article-alpha.pdf", "good"),
            remote_pdf("broken.pdf", "bad"),
        ];
        let good_pdf = include_bytes!("../../fuzz/corpus/pdf_bytes/article-alpha.pdf").to_vec();
        let results = process_files(
            &files,
            &output_dir,
            DEFAULT_MAX_PDF_BYTES as u64,
            move |file| {
                let good_pdf = good_pdf.clone();
                async move {
                    if file.provider_id == "good" {
                        Ok(good_pdf)
                    } else {
                        Err("download failed".into())
                    }
                }
            },
        )
        .await;
        assert!(results[0].error.is_none());
        assert_eq!(results[1].error.as_deref(), Some("download failed"));
        assert_eq!(
            file_failure_message(&results[1]).as_deref(),
            Some("Failed broken.pdf: download failed")
        );
        assert_eq!(
            completion_summary(2, 1, 1),
            "Processed 2 PDF files; 1 succeeded, 1 failed."
        );
        assert_eq!(
            exit_code(results.iter().any(|result| result.error.is_some())),
            ExitCode::FAILURE
        );
        assert_eq!(
            exit_code(results.iter().all(|result| result.error.is_none())),
            ExitCode::SUCCESS
        );
        let output = tokio::fs::read_to_string(output_dir.join("article-alpha.md"))
            .await
            .unwrap();
        assert!(!output.trim().is_empty());
        let _ = tokio::fs::remove_dir_all(output_dir.parent().unwrap().parent().unwrap()).await;
    }

    #[tokio::test]
    async fn reports_an_unwritable_output_path() {
        let parent = temporary_directory();
        tokio::fs::create_dir_all(&parent).await.unwrap();
        let file_path = parent.join("not-a-directory");
        tokio::fs::write(&file_path, "file").await.unwrap();
        let error = ensure_output_directory(&file_path.join("child"))
            .await
            .unwrap_err();
        assert!(error.starts_with("could not create output directory:"));
        let _ = tokio::fs::remove_dir_all(parent).await;
    }

    #[test]
    fn redacts_urls_from_diagnostics() {
        assert_eq!(
            safe_error_text("request failed at https://host.example/path?secret=1 timeout"),
            "request failed at [URL redacted] timeout"
        );
    }
}
