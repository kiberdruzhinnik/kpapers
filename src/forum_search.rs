use axum::{
    Json,
    extract::{Path, State},
    http::StatusCode,
};
use chrono::{DateTime, Duration as ChronoDuration, Utc};
use serde::{Deserialize, Serialize};
use sqlx::{FromRow, SqlitePool};
use std::{
    collections::HashSet,
    sync::{Mutex, OnceLock},
    time::Duration,
};

/// The public Skladchik origin is adapter configuration so a hostname change
/// does not require rewriting saved searches.
const FORUM_ORIGIN: &str = "https://hq017.skladchik.org";
const DEFAULT_DISCOVERY_INTERVAL_SECONDS: i64 = 3600;
const MIN_DISCOVERY_INTERVAL_SECONDS: i64 = 60;
const MAX_DISCOVERY_INTERVAL_SECONDS: i64 = 7 * 24 * 60 * 60;
const MAX_RESULT_PAGES: usize = 10;
const REQUEST_TIMEOUT_SECONDS: u64 = 15;
const SEARCH_TIMEOUT_SECONDS: u64 = 90;
const INTERVAL_SETTING: &str = "forum_discovery_interval_seconds";
const LAST_DISCOVERY_SETTING: &str = "forum_discovery_last_attempt_at";

#[derive(Serialize, FromRow, Clone)]
pub struct Search {
    pub id: String,
    pub feed_id: String,
    pub feed_name: String,
    pub term: String,
    pub year: i64,
    pub last_attempt_at: Option<String>,
    pub last_result: Option<String>,
    pub last_error: Option<String>,
}

#[derive(Deserialize)]
pub struct SearchInput {
    pub feed_id: String,
    pub term: String,
    pub year: i64,
}

#[derive(Serialize, FromRow)]
pub struct DiscoveredThread {
    pub id: String,
    pub title: String,
    pub canonical_url: String,
    pub month: i64,
    pub first_seen_at: String,
    pub last_seen_at: String,
}

#[derive(Serialize)]
pub struct MonthThreads {
    pub month: i64,
    pub source_linked: bool,
    pub manual_thread_url: Option<String>,
    pub threads: Vec<DiscoveredThread>,
}

#[derive(Deserialize)]
pub struct ManualThreadUrlInput {
    pub url: String,
}

#[derive(Serialize)]
pub struct SearchResults {
    pub search: Search,
    pub months: Vec<MonthThreads>,
}

#[derive(Serialize)]
pub struct DiscoverySummary {
    pub discovered_threads: usize,
    pub search: Search,
}

#[derive(Serialize, Deserialize)]
pub struct ForumDiscoverySettings {
    pub interval_seconds: i64,
}

fn valid_search_input(input: &SearchInput) -> bool {
    !input.term.trim().is_empty() && (1..=9999).contains(&input.year)
}

fn valid_interval(seconds: i64) -> bool {
    (MIN_DISCOVERY_INTERVAL_SECONDS..=MAX_DISCOVERY_INTERVAL_SECONDS).contains(&seconds)
}

async fn load_search(pool: &SqlitePool, id: &str) -> Result<Option<Search>, sqlx::Error> {
    sqlx::query_as::<_, Search>(
        "SELECT s.id, s.feed_id, f.display_name AS feed_name, s.term, s.year, \
                s.last_attempt_at, s.last_result, s.last_error \
         FROM feed_searches s JOIN feeds f ON f.id=s.feed_id WHERE s.id=?",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
}

pub async fn list(State(pool): State<SqlitePool>) -> Result<Json<Vec<Search>>, StatusCode> {
    sqlx::query_as::<_, Search>(
        "SELECT s.id, s.feed_id, f.display_name AS feed_name, s.term, s.year, \
                s.last_attempt_at, s.last_result, s.last_error \
         FROM feed_searches s JOIN feeds f ON f.id=s.feed_id \
         ORDER BY f.display_name, s.created_at",
    )
    .fetch_all(&pool)
    .await
    .map(Json)
    .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)
}

pub async fn create(
    State(pool): State<SqlitePool>,
    Json(input): Json<SearchInput>,
) -> Result<(StatusCode, Json<Search>), StatusCode> {
    if !valid_search_input(&input) {
        return Err(StatusCode::BAD_REQUEST);
    }
    let feed_active: Option<i64> = sqlx::query_scalar("SELECT active FROM feeds WHERE id=?")
        .bind(input.feed_id.trim())
        .fetch_optional(&pool)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    match feed_active {
        None => return Err(StatusCode::NOT_FOUND),
        Some(0) => return Err(StatusCode::BAD_REQUEST),
        Some(_) => {}
    }
    let id = uuid::Uuid::new_v4().to_string();
    let result =
        sqlx::query("INSERT INTO feed_searches (id, feed_id, term, year) VALUES (?, ?, ?, ?)")
            .bind(&id)
            .bind(input.feed_id.trim())
            .bind(input.term.trim())
            .bind(input.year)
            .execute(&pool)
            .await;
    match result {
        Ok(_) => {}
        Err(error) if is_unique_violation(&error) => return Err(StatusCode::CONFLICT),
        Err(_) => return Err(StatusCode::INTERNAL_SERVER_ERROR),
    }
    let search = load_search(&pool, &id)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?
        .ok_or(StatusCode::INTERNAL_SERVER_ERROR)?;
    Ok((StatusCode::CREATED, Json(search)))
}

pub async fn update(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
    Json(input): Json<SearchInput>,
) -> Result<Json<Search>, StatusCode> {
    if !valid_search_input(&input) {
        return Err(StatusCode::BAD_REQUEST);
    }
    let current: Option<(String, String, i64)> =
        sqlx::query_as("SELECT feed_id, term, year FROM feed_searches WHERE id=?")
            .bind(&id)
            .fetch_optional(&pool)
            .await
            .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    let Some((current_feed, current_term, current_year)) = current else {
        return Err(StatusCode::NOT_FOUND);
    };
    let feed_exists: bool = sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM feeds WHERE id=?)")
        .bind(input.feed_id.trim())
        .fetch_one(&pool)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    if !feed_exists {
        return Err(StatusCode::NOT_FOUND);
    }
    let conflicting: bool = sqlx::query_scalar(
        "SELECT EXISTS(SELECT 1 FROM feed_searches WHERE feed_id=? AND year=? AND id<>?)",
    )
    .bind(input.feed_id.trim())
    .bind(input.year)
    .bind(&id)
    .fetch_one(&pool)
    .await
    .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    if conflicting {
        return Err(StatusCode::CONFLICT);
    }
    let feed_id = input.feed_id.trim();
    let term = input.term.trim();
    let criteria_changed =
        current_feed != feed_id || current_term != term || current_year != input.year;
    let mut transaction = pool
        .begin()
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    let result = sqlx::query(
        "UPDATE feed_searches SET feed_id=?, term=?, year=?, \
            last_attempt_at=CASE WHEN ? THEN NULL ELSE last_attempt_at END, \
            last_result=CASE WHEN ? THEN NULL ELSE last_result END, \
            last_error=CASE WHEN ? THEN NULL ELSE last_error END, \
            updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(feed_id)
    .bind(term)
    .bind(input.year)
    .bind(criteria_changed)
    .bind(criteria_changed)
    .bind(criteria_changed)
    .bind(&id)
    .execute(&mut *transaction)
    .await;
    match result {
        Ok(done) if done.rows_affected() > 0 => {}
        Ok(_) => return Err(StatusCode::NOT_FOUND),
        Err(error) if is_unique_violation(&error) => return Err(StatusCode::CONFLICT),
        Err(_) => return Err(StatusCode::INTERNAL_SERVER_ERROR),
    }
    if criteria_changed {
        sqlx::query("DELETE FROM discovered_threads WHERE search_id=?")
            .bind(&id)
            .execute(&mut *transaction)
            .await
            .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    }
    transaction
        .commit()
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    load_search(&pool, &id)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?
        .map(Json)
        .ok_or(StatusCode::INTERNAL_SERVER_ERROR)
}

pub async fn remove(Path(id): Path<String>, State(pool): State<SqlitePool>) -> StatusCode {
    match sqlx::query("DELETE FROM feed_searches WHERE id=?")
        .bind(id)
        .execute(&pool)
        .await
    {
        Ok(done) if done.rows_affected() > 0 => StatusCode::NO_CONTENT,
        Ok(_) => StatusCode::NOT_FOUND,
        Err(_) => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

pub async fn results(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Json<SearchResults>, StatusCode> {
    let search = load_search(&pool, &id)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?
        .ok_or(StatusCode::NOT_FOUND)?;
    let threads = sqlx::query_as::<_, DiscoveredThread>(
        "SELECT id, title, canonical_url, month, first_seen_at, last_seen_at \
         FROM discovered_threads WHERE search_id=? \
         ORDER BY month, last_seen_at DESC, title",
    )
    .bind(&id)
    .fetch_all(&pool)
    .await
    .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    let mut months = (1..=12)
        .map(|month| MonthThreads {
            month,
            source_linked: false,
            manual_thread_url: None,
            threads: Vec::new(),
        })
        .collect::<Vec<_>>();
    let linked_months =
        sqlx::query_scalar::<_, i64>("SELECT month FROM feed_months WHERE feed_id=? AND year=?")
            .bind(&search.feed_id)
            .bind(search.year)
            .fetch_all(&pool)
            .await
            .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    for month in linked_months {
        if let Some(bucket) = months.get_mut((month - 1) as usize) {
            bucket.source_linked = true;
        }
    }
    let manual_urls = sqlx::query_as::<_, (i64, String)>(
        "SELECT month, url FROM manual_search_month_urls WHERE search_id=?",
    )
    .bind(&id)
    .fetch_all(&pool)
    .await
    .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    for (month, url) in manual_urls {
        if let Some(bucket) = months.get_mut((month - 1) as usize) {
            bucket.manual_thread_url = Some(url);
        }
    }
    for thread in threads {
        if let Some(bucket) = months.get_mut((thread.month - 1) as usize) {
            bucket.threads.push(thread);
        }
    }
    Ok(Json(SearchResults { search, months }))
}

pub async fn set_manual_thread_url(
    Path((id, month)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
    Json(input): Json<ManualThreadUrlInput>,
) -> Result<StatusCode, StatusCode> {
    if !(1..=12).contains(&month) || !valid_manual_thread_url(&input.url) {
        return Err(StatusCode::BAD_REQUEST);
    }
    let result = sqlx::query(
        "INSERT INTO manual_search_month_urls (search_id, month, url) VALUES (?, ?, ?) \
         ON CONFLICT(search_id, month) DO UPDATE SET url=excluded.url, updated_at=CURRENT_TIMESTAMP",
    )
    .bind(id)
    .bind(month)
    .bind(input.url.trim())
    .execute(&pool)
    .await
    .map_err(|error| {
        if matches!(error, sqlx::Error::Database(_)) {
            StatusCode::NOT_FOUND
        } else {
            StatusCode::INTERNAL_SERVER_ERROR
        }
    })?;
    if result.rows_affected() == 1 {
        Ok(StatusCode::NO_CONTENT)
    } else {
        Err(StatusCode::NOT_FOUND)
    }
}

pub async fn remove_manual_thread_url(
    Path((id, month)): Path<(String, i64)>,
    State(pool): State<SqlitePool>,
) -> Result<StatusCode, StatusCode> {
    if !(1..=12).contains(&month) {
        return Err(StatusCode::BAD_REQUEST);
    }
    let result = sqlx::query("DELETE FROM manual_search_month_urls WHERE search_id=? AND month=?")
        .bind(id)
        .bind(month)
        .execute(&pool)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    if result.rows_affected() > 0 {
        Ok(StatusCode::NO_CONTENT)
    } else {
        Err(StatusCode::NOT_FOUND)
    }
}

fn valid_manual_thread_url(value: &str) -> bool {
    let Ok(url) = url::Url::parse(value.trim()) else {
        return false;
    };
    let Some(host) = url.host_str() else {
        return false;
    };
    let mut path_segments = url.path_segments().into_iter().flatten();
    let is_thread_path = path_segments.next() == Some("threads")
        && path_segments
            .next()
            .is_some_and(|segment| !segment.is_empty());
    url.scheme() == "https"
        && (host == "skladchik.org" || host.ends_with(".skladchik.org"))
        && is_thread_path
        && url.username().is_empty()
        && url.password().is_none()
}

pub async fn discover(
    Path(id): Path<String>,
    State(pool): State<SqlitePool>,
) -> Result<Json<DiscoverySummary>, StatusCode> {
    let exists: bool = sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM feed_searches WHERE id=?)")
        .bind(&id)
        .fetch_one(&pool)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    if !exists {
        return Err(StatusCode::NOT_FOUND);
    }
    let discovered_threads = run_search_discovery(&pool, &id)
        .await
        .map_err(|_| StatusCode::BAD_GATEWAY)?;
    let search = load_search(&pool, &id)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?
        .ok_or(StatusCode::NOT_FOUND)?;
    Ok(Json(DiscoverySummary {
        discovered_threads,
        search,
    }))
}

pub async fn get_settings(
    State(pool): State<SqlitePool>,
) -> Result<Json<ForumDiscoverySettings>, StatusCode> {
    let interval_seconds = discovery_interval(&pool)
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    Ok(Json(ForumDiscoverySettings { interval_seconds }))
}

pub async fn set_settings(
    State(pool): State<SqlitePool>,
    Json(input): Json<ForumDiscoverySettings>,
) -> Result<Json<ForumDiscoverySettings>, StatusCode> {
    if !valid_interval(input.interval_seconds) {
        return Err(StatusCode::BAD_REQUEST);
    }
    write_setting(&pool, INTERVAL_SETTING, &input.interval_seconds.to_string())
        .await
        .map_err(|_| StatusCode::INTERNAL_SERVER_ERROR)?;
    Ok(Json(input))
}

async fn read_setting(pool: &SqlitePool, key: &str) -> Result<Option<String>, sqlx::Error> {
    sqlx::query_scalar::<_, String>("SELECT value FROM application_settings WHERE key=?")
        .bind(key)
        .fetch_optional(pool)
        .await
}

async fn write_setting(pool: &SqlitePool, key: &str, value: &str) -> Result<(), sqlx::Error> {
    sqlx::query(
        "INSERT INTO application_settings (key, value) VALUES (?, ?) \
         ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP",
    )
    .bind(key)
    .bind(value)
    .execute(pool)
    .await
    .map(|_| ())
}

async fn discovery_interval(pool: &SqlitePool) -> Result<i64, sqlx::Error> {
    let raw = read_setting(pool, INTERVAL_SETTING).await?;
    Ok(raw
        .and_then(|value| value.parse::<i64>().ok())
        .filter(|value| valid_interval(*value))
        .unwrap_or(DEFAULT_DISCOVERY_INTERVAL_SECONDS))
}

fn discovery_due(last_attempt: Option<DateTime<Utc>>, now: DateTime<Utc>, interval: i64) -> bool {
    last_attempt.is_none_or(|last| now >= last + ChronoDuration::seconds(interval))
}

/// Claim one global discovery run when the configured interval has elapsed.
///
/// The global last-attempt marker is written only when at least one configured
/// search is due, so an empty workspace does not record meaningless runs.
async fn claim_due_discovery(
    pool: &SqlitePool,
    now: DateTime<Utc>,
    interval: i64,
) -> Result<Vec<String>, sqlx::Error> {
    let last_attempt = read_setting(pool, LAST_DISCOVERY_SETTING)
        .await?
        .and_then(|value| DateTime::parse_from_rfc3339(&value).ok())
        .map(|value| value.with_timezone(&Utc));
    if !discovery_due(last_attempt, now, interval) {
        return Ok(Vec::new());
    }
    let search_ids = sqlx::query_scalar::<_, String>(
        "SELECT s.id FROM feed_searches s JOIN feeds f ON f.id=s.feed_id \
         WHERE f.active=1 AND length(trim(s.term))>0 AND s.year BETWEEN 1 AND 9999 \
         ORDER BY s.created_at, s.id",
    )
    .fetch_all(pool)
    .await?;
    if search_ids.is_empty() {
        return Ok(search_ids);
    }
    write_setting(pool, LAST_DISCOVERY_SETTING, &now.to_rfc3339()).await?;
    Ok(search_ids)
}

/// Run every due search sequentially. Cloud-folder refresh jobs are handled by
/// the same scheduler tick but remain completely independent.
pub async fn run_due_discovery(pool: &SqlitePool) -> Result<usize, sqlx::Error> {
    let interval = discovery_interval(pool).await?;
    let search_ids = claim_due_discovery(pool, Utc::now(), interval).await?;
    let mut completed = 0;
    for search_id in search_ids {
        match run_search_discovery(pool, &search_id).await {
            Ok(_) => completed += 1,
            Err(error) => tracing::error!(
                event = "forum_search_discovery_failed",
                operation = "discover_forum_search",
                search_id = %search_id,
                error = %error,
                "forum search discovery failed"
            ),
        }
    }
    Ok(completed)
}

#[derive(Clone, Debug)]
pub struct ParsedThread {
    pub title: String,
    pub canonical_url: String,
    pub month: i64,
}

#[derive(Debug)]
pub struct SearchPage {
    pub threads: Vec<ParsedThread>,
    pub next: Option<String>,
}

/// Fetch every result page for a saved term and year using the public
/// title-only search, then return threads that name a month in that year.
pub async fn fetch_search(
    term: &str,
    year: i64,
    proxy: &crate::proxy::EffectiveProxy,
) -> Result<Vec<ParsedThread>, String> {
    let html = fetch_first_page(term, year, proxy).await?;
    let mut threads = Vec::new();
    let mut seen = HashSet::new();
    let mut page = parse_search_page(&html, FORUM_ORIGIN, year)?;
    collect_page(&mut threads, &mut seen, page.threads);
    let client = forum_client(proxy)?;
    let mut pages = 1;
    while let Some(next) = page.next.take() {
        if pages >= MAX_RESULT_PAGES {
            return Err(format!(
                "forum search exceeded the {MAX_RESULT_PAGES}-page result limit"
            ));
        }
        pages += 1;
        let response = client.get(&next).send().await.map_err(|error| {
            proxy.redact_text(&format!("forum results page request failed: {error}"))
        })?;
        if !response.status().is_success() {
            return Err(format!(
                "forum results page failed with status {}",
                response.status()
            ));
        }
        let html = response.text().await.map_err(|error| {
            proxy.redact_text(&format!("forum results page read failed: {error}"))
        })?;
        page = parse_search_page(&html, FORUM_ORIGIN, year)?;
        collect_page(&mut threads, &mut seen, page.threads);
    }
    Ok(threads)
}

fn collect_page(
    threads: &mut Vec<ParsedThread>,
    seen: &mut HashSet<String>,
    page_threads: Vec<ParsedThread>,
) {
    for thread in page_threads {
        if seen.insert(thread.canonical_url.clone()) {
            threads.push(thread);
        }
    }
}

fn forum_client(proxy: &crate::proxy::EffectiveProxy) -> Result<reqwest::Client, String> {
    proxy
        .configure(
            reqwest::Client::builder()
                .user_agent("kpapers-forum-search/0.1")
                .timeout(Duration::from_secs(REQUEST_TIMEOUT_SECONDS))
                .redirect(reqwest::redirect::Policy::limited(5)),
        )
        .and_then(|builder| builder.build())
        .map_err(|error| proxy.redact_text(&format!("could not configure forum request: {error}")))
}

async fn fetch_first_page(
    term: &str,
    year: i64,
    proxy: &crate::proxy::EffectiveProxy,
) -> Result<String, String> {
    if let Some(path) = forum_fixture_path() {
        return tokio::fs::read_to_string(&path).await.map_err(|error| {
            proxy.redact_text(&format!("could not read forum search fixture: {error}"))
        });
    }
    if std::env::var("E2E_FIXTURE_MODE").ok().as_deref() == Some("true") {
        return Err("forum search fixture is not available".to_owned());
    }
    let body = search_form_body(term, year);
    let response = forum_client(proxy)?
        .post(format!("{FORUM_ORIGIN}/search/search"))
        .header(
            reqwest::header::CONTENT_TYPE,
            "application/x-www-form-urlencoded",
        )
        .body(body)
        .send()
        .await
        .map_err(|error| proxy.redact_text(&format!("forum search request failed: {error}")))?;
    if !response.status().is_success() {
        return Err(format!(
            "forum search failed with status {}",
            response.status()
        ));
    }
    response
        .text()
        .await
        .map_err(|error| proxy.redact_text(&format!("forum search response read failed: {error}")))
}

fn search_form_body(term: &str, year: i64) -> String {
    let query = format!("{} {}", term.trim(), year);
    url::form_urlencoded::Serializer::new(String::new())
        .append_pair("keywords", &query)
        .append_pair("order", "date")
        .append_pair("title_only", "1")
        .finish()
}

fn forum_fixture_path() -> Option<std::path::PathBuf> {
    if std::env::var("E2E_FIXTURE_MODE").ok().as_deref() != Some("true") {
        return None;
    }
    let directory = std::env::var("E2E_FIXTURE_DIR").ok()?;
    let path = std::path::Path::new(&directory).join("forum-search.html");
    path.is_file().then_some(path)
}

pub fn parse_search_page(html: &str, origin: &str, year: i64) -> Result<SearchPage, String> {
    let Some(marker) = html.find("searchResultsList") else {
        if html.contains("Ничего не найдено") {
            return Ok(SearchPage {
                threads: Vec::new(),
                next: None,
            });
        }
        return Err("forum search response was not a results page".to_owned());
    };
    let list_start = html[..marker].rfind("<ol").unwrap_or(marker);
    let list_end = html[marker..]
        .find("</ol>")
        .map(|end| marker + end)
        .unwrap_or(html.len());
    let list = &html[list_start..list_end];
    let mut threads = Vec::new();
    let mut seen = HashSet::new();
    for row in thread_rows(list) {
        if let Some(thread) = parse_thread_row(row, origin, year)
            && seen.insert(thread.canonical_url.clone())
        {
            threads.push(thread);
        }
    }
    Ok(SearchPage {
        threads,
        next: next_page_url(html, origin),
    })
}

fn thread_rows(list: &str) -> Vec<&str> {
    let mut rows = Vec::new();
    let mut cursor = 0;
    while let Some(relative) = list[cursor..].find("<li") {
        let start = cursor + relative;
        let Some(tag_end_relative) = list[start..].find('>') else {
            break;
        };
        let tag_end = start + tag_end_relative;
        if list[start..=tag_end].contains("searchResult thread") {
            let Some(row_end_relative) = list[tag_end..].find("</li>") else {
                break;
            };
            let row_end = tag_end + row_end_relative + "</li>".len();
            rows.push(&list[start..row_end]);
            cursor = row_end;
        } else {
            cursor = tag_end + 1;
        }
    }
    rows
}

fn parse_thread_row(row: &str, origin: &str, year: i64) -> Option<ParsedThread> {
    let heading_start = row.find("<h3")?;
    let heading_end = row[heading_start..].find("</h3>")? + heading_start;
    let heading = &row[heading_start..heading_end];
    let anchor_start = heading.find("<a ")?;
    let anchor_end = heading[anchor_start..].find('>')? + anchor_start;
    let anchor = &heading[anchor_start..=anchor_end];
    let href = attribute(anchor, "href")?;
    let title = strip_tags(&heading[anchor_end + 1..]);
    if title.is_empty() {
        return None;
    }
    let month = month_from_title(&title, year)?;
    let canonical_url = canonical_thread_url(origin, &href)?;
    Some(ParsedThread {
        title,
        canonical_url,
        month,
    })
}

fn next_page_url(html: &str, origin: &str) -> Option<String> {
    if let Some(start) = html.find("<link rel=\"next\"")
        && let Some(tag_end) = html[start..].find('>').map(|end| start + end)
        && let Some(href) = attribute(&html[start..=tag_end], "href")
    {
        return page_url(origin, &href);
    }
    let marker = html.find("pageNav-jump--next")?;
    let start = html[..marker].rfind('<')?;
    let end = html[marker..].find('>')? + marker;
    let href = attribute(&html[start..=end], "href")?;
    page_url(origin, &href)
}

fn attribute(tag: &str, name: &str) -> Option<String> {
    let needle = format!("{name}=\"");
    let start = tag.find(&needle)? + needle.len();
    let end = tag[start..].find('"')? + start;
    Some(decode_html(&tag[start..end]))
}

fn page_url(origin: &str, href: &str) -> Option<String> {
    let base = url::Url::parse(origin).ok()?;
    base.join(href).ok().map(|url| url.to_string())
}

fn canonical_thread_url(origin: &str, href: &str) -> Option<String> {
    let base = url::Url::parse(origin).ok()?;
    let mut url = base.join(href).ok()?;
    url.set_query(None);
    url.set_fragment(None);
    Some(url.to_string())
}

fn strip_tags(fragment: &str) -> String {
    let mut text = String::with_capacity(fragment.len());
    let mut in_tag = false;
    for character in fragment.chars() {
        match character {
            '<' => in_tag = true,
            '>' => in_tag = false,
            _ if !in_tag => text.push(character),
            _ => {}
        }
    }
    decode_html(&text)
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
}

fn decode_html(value: &str) -> String {
    let mut output = String::with_capacity(value.len());
    let mut characters = value.char_indices().peekable();
    while let Some((index, character)) = characters.next() {
        if character != '&' {
            output.push(character);
            continue;
        }
        let rest = &value[index + 1..];
        let Some(end) = rest.find(';') else {
            output.push(character);
            continue;
        };
        if end > 10 {
            output.push(character);
            continue;
        }
        let entity = &rest[..end];
        let decoded = match entity {
            "amp" => Some('&'),
            "lt" => Some('<'),
            "gt" => Some('>'),
            "quot" => Some('"'),
            "apos" | "#039" | "#39" => Some('\''),
            "nbsp" => Some(' '),
            "laquo" => Some('«'),
            "raquo" => Some('»'),
            "mdash" => Some('—'),
            "ndash" => Some('–'),
            "hellip" => Some('…'),
            "lsquo" => Some('‘'),
            "rsquo" => Some('’'),
            "ldquo" => Some('“'),
            "rdquo" => Some('”'),
            "copy" => Some('©'),
            "reg" => Some('®'),
            "trade" => Some('™'),
            _ if entity.starts_with("#x") || entity.starts_with("#X") => {
                u32::from_str_radix(&entity[2..], 16)
                    .ok()
                    .and_then(char::from_u32)
            }
            _ if entity.starts_with('#') => {
                entity[1..].parse::<u32>().ok().and_then(char::from_u32)
            }
            _ => None,
        };
        if let Some(decoded) = decoded {
            output.push(decoded);
            for _ in 0..=end {
                characters.next();
            }
        } else {
            output.push(character);
        }
    }
    output
}

fn month_from_title(title: &str, year: i64) -> Option<i64> {
    let lower = title.to_lowercase();
    let tokens = lower
        .split(|character: char| !character.is_alphanumeric())
        .filter(|token| !token.is_empty())
        .collect::<Vec<_>>();
    let year_token = year.to_string();
    for (index, token) in tokens.iter().enumerate() {
        let Some(month) = month_for_token(token) else {
            continue;
        };
        let start = index.saturating_sub(2);
        let end = (index + 3).min(tokens.len());
        if tokens[start..end].contains(&year_token.as_str()) {
            return Some(month);
        }
    }
    None
}

fn month_for_token(token: &str) -> Option<i64> {
    if token.starts_with("январ") {
        Some(1)
    } else if token.starts_with("феврал") {
        Some(2)
    } else if token.starts_with("март") {
        Some(3)
    } else if token.starts_with("апрел") {
        Some(4)
    } else if matches!(token, "май" | "мая" | "мае" | "маю" | "маем") {
        Some(5)
    } else if token.starts_with("июн") {
        Some(6)
    } else if token.starts_with("июл") {
        Some(7)
    } else if token.starts_with("август") {
        Some(8)
    } else if token.starts_with("сентябр") {
        Some(9)
    } else if token.starts_with("октябр") {
        Some(10)
    } else if token.starts_with("ноябр") {
        Some(11)
    } else if token.starts_with("декабр") {
        Some(12)
    } else {
        None
    }
}

fn is_unique_violation(error: &sqlx::Error) -> bool {
    matches!(error, sqlx::Error::Database(database) if database.is_unique_violation())
}

struct RunningGuard(String);

impl RunningGuard {
    fn acquire(search_id: &str) -> Option<Self> {
        let mut running = running_searches()
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());
        running
            .insert(search_id.to_owned())
            .then(|| Self(search_id.to_owned()))
    }
}

impl Drop for RunningGuard {
    fn drop(&mut self) {
        let mut running = running_searches()
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());
        running.remove(&self.0);
    }
}

fn running_searches() -> &'static Mutex<HashSet<String>> {
    static RUNNING: OnceLock<Mutex<HashSet<String>>> = OnceLock::new();
    RUNNING.get_or_init(|| Mutex::new(HashSet::new()))
}

/// Discover one saved search, persist new threads idempotently, and record the
/// outcome. A failed fetch or parse leaves previously stored threads intact.
pub async fn run_search_discovery(pool: &SqlitePool, search_id: &str) -> Result<usize, String> {
    let Some(guard) = RunningGuard::acquire(search_id) else {
        return Ok(0);
    };
    let target = sqlx::query_as::<_, (String, String, i64)>(
        "SELECT s.term, s.feed_id, s.year FROM feed_searches s JOIN feeds f ON f.id=s.feed_id WHERE s.id=?",
    )
    .bind(search_id)
    .fetch_optional(pool)
    .await
    .map_err(|error| format!("could not load forum search: {error}"))?
    .ok_or_else(|| "forum search no longer exists".to_owned())?;
    let proxy = match crate::proxy::resolve_for_feed(pool, &target.1).await {
        Ok(proxy) => proxy,
        Err(error) => {
            let error = error.to_string();
            record_failure(pool, search_id, &error).await;
            return Err(error);
        }
    };
    let fetched = tokio::time::timeout(
        Duration::from_secs(SEARCH_TIMEOUT_SECONDS),
        fetch_search(&target.0, target.2, &proxy),
    )
    .await;
    let threads = match fetched {
        Ok(Ok(threads)) => threads,
        Ok(Err(error)) => {
            let error = proxy.redact_text(&truncate_error(error));
            record_failure(pool, search_id, &error).await;
            return Err(error);
        }
        Err(_) => {
            let error = "forum search timed out".to_owned();
            record_failure(pool, search_id, &error).await;
            return Err(error);
        }
    };
    let count = threads.len();
    if let Err(error) = persist_discovery(pool, search_id, &threads).await {
        let message = format!("could not save discovered threads: {error}");
        record_failure(pool, search_id, &message).await;
        return Err(message);
    }
    drop(guard);
    Ok(count)
}

/// Upsert newly parsed results by canonical URL. Existing rows are never
/// deleted, so an empty or failed later check cannot erase tracking history.
pub async fn persist_discovery(
    pool: &SqlitePool,
    search_id: &str,
    threads: &[ParsedThread],
) -> Result<(), sqlx::Error> {
    let mut transaction = pool.begin().await?;
    let now = Utc::now().to_rfc3339();
    for thread in threads {
        sqlx::query(
            "INSERT INTO discovered_threads \
                (id, search_id, title, canonical_url, month, first_seen_at, last_seen_at) \
             VALUES (?, ?, ?, ?, ?, ?, ?) \
             ON CONFLICT(search_id, canonical_url) DO UPDATE SET \
                title=excluded.title, month=excluded.month, last_seen_at=excluded.last_seen_at",
        )
        .bind(uuid::Uuid::new_v4().to_string())
        .bind(search_id)
        .bind(&thread.title)
        .bind(&thread.canonical_url)
        .bind(thread.month)
        .bind(&now)
        .bind(&now)
        .execute(&mut *transaction)
        .await?;
    }
    sqlx::query(
        "UPDATE feed_searches SET last_attempt_at=?, last_result='success', \
            last_error=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(&now)
    .bind(search_id)
    .execute(&mut *transaction)
    .await?;
    transaction.commit().await
}

async fn record_failure(pool: &SqlitePool, search_id: &str, error: &str) {
    let now = Utc::now().to_rfc3339();
    let _ = sqlx::query(
        "UPDATE feed_searches SET last_attempt_at=?, last_result='failure', \
            last_error=?, updated_at=CURRENT_TIMESTAMP WHERE id=?",
    )
    .bind(now)
    .bind(truncate_error(error.to_owned()))
    .bind(search_id)
    .execute(pool)
    .await;
}

fn truncate_error(mut error: String) -> String {
    const MAX_ERROR_CHARS: usize = 500;
    if error.chars().count() > MAX_ERROR_CHARS {
        error = error.chars().take(MAX_ERROR_CHARS - 3).collect();
        error.push_str("...");
    }
    error
}

#[cfg(test)]
mod tests {
    use super::*;

    async fn insert_feed(pool: &SqlitePool, id: &str, name: &str, active: bool) {
        sqlx::query("INSERT INTO feeds (id, slug, display_name, active) VALUES (?, ?, ?, ?)")
            .bind(id)
            .bind(id)
            .bind(name)
            .bind(active)
            .execute(pool)
            .await
            .unwrap();
    }

    async fn insert_search(pool: &SqlitePool, id: &str, feed_id: &str, term: &str, year: i64) {
        sqlx::query("INSERT INTO feed_searches (id, feed_id, term, year) VALUES (?, ?, ?, ?)")
            .bind(id)
            .bind(feed_id)
            .bind(term)
            .bind(year)
            .execute(pool)
            .await
            .unwrap();
    }

    #[test]
    fn parses_russian_months_and_requires_the_configured_year() {
        let html = include_str!("../tests/fixtures/forum-search/results.html");
        let page = parse_search_page(html, "https://forum.example", 2026).unwrap();
        let titles = page
            .threads
            .iter()
            .map(|thread| {
                (
                    thread.title.as_str(),
                    thread.month,
                    thread.canonical_url.as_str(),
                )
            })
            .collect::<Vec<_>>();
        assert_eq!(
            titles,
            vec![
                (
                    "Открыто Складчина «Зима» (декабрь 2026) [Автор]",
                    12,
                    "https://forum.example/threads/zima.101/"
                ),
                (
                    "Складчина «Весна» — март 2026",
                    3,
                    "https://forum.example/threads/vesna.102/"
                ),
                (
                    "Складчина «Два месяца» 9 декабря 2026 - 8 января 2027",
                    12,
                    "https://forum.example/threads/dva-mesyaca.103/"
                ),
                (
                    "Складчина «Второй декабрь» (декабрь 2026)",
                    12,
                    "https://forum.example/threads/vtoroj-dekabr.104/"
                ),
            ]
        );
        assert_eq!(
            page.next.as_deref(),
            Some("https://forum.example/search/1/?page=2&q=test+2026&o=date")
        );
    }

    #[test]
    fn parses_all_twelve_title_only_coffee_banker_results() {
        let html = include_str!("../tests/fixtures/forum-search/coffee-banker-2026.html");
        let page = parse_search_page(html, FORUM_ORIGIN, 2026).unwrap();
        assert_eq!(page.threads.len(), 12);
        let mut months = page
            .threads
            .iter()
            .map(|thread| thread.month)
            .collect::<Vec<_>>();
        months.sort_unstable();
        assert_eq!(months, (1..=12).collect::<Vec<_>>());
        assert!(page.threads.iter().any(|thread| thread.month == 2));
        assert!(page.threads.iter().any(|thread| thread.month == 3));
        assert!(page.threads.iter().any(|thread| thread.month == 4));
        let request =
            url::form_urlencoded::parse(search_form_body("кофе с банкиром", 2026).as_bytes())
                .into_owned()
                .collect::<std::collections::HashMap<_, _>>();
        assert_eq!(request.get("title_only").map(String::as_str), Some("1"));
    }

    #[test]
    fn validates_supported_manual_thread_urls() {
        assert!(valid_manual_thread_url(
            "https://hq017.skladchik.org/threads/topic.123/"
        ));
        assert!(valid_manual_thread_url(
            "https://v32.skladchik.org/threads/topic.123/"
        ));
        assert!(!valid_manual_thread_url(
            "http://hq017.skladchik.org/threads/topic.123/"
        ));
        assert!(!valid_manual_thread_url(
            "https://example.org/threads/topic.123/"
        ));
        assert!(!valid_manual_thread_url(
            "https://hq017.skladchik.org/search/123/"
        ));
        assert!(!valid_manual_thread_url(
            "https://hq017.skladchik.org/threads/"
        ));
        assert!(!valid_manual_thread_url(
            "https://hq017.skladchik.org/threads//"
        ));
        assert!(!valid_manual_thread_url(
            "https://user@hq017.skladchik.org/threads/topic.123/"
        ));
    }

    #[tokio::test]
    async fn manual_thread_urls_are_month_scoped_and_survive_discovery_updates() {
        let (pool, path) = crate::test_support::database().await;
        insert_feed(&pool, "feed", "Feed", true).await;
        insert_search(&pool, "search", "feed", "coffee", 2026).await;
        insert_search(&pool, "other-search", "feed", "coffee", 2027).await;

        assert_eq!(
            set_manual_thread_url(
                Path(("search".into(), 2)),
                State(pool.clone()),
                Json(ManualThreadUrlInput {
                    url: "https://hq017.skladchik.org/threads/feb.2/".into()
                }),
            )
            .await,
            Ok(StatusCode::NO_CONTENT)
        );
        assert_eq!(
            set_manual_thread_url(
                Path(("search".into(), 2)),
                State(pool.clone()),
                Json(ManualThreadUrlInput {
                    url: "https://hq017.skladchik.org/threads/feb-updated.2/".into()
                }),
            )
            .await,
            Ok(StatusCode::NO_CONTENT)
        );
        assert_eq!(
            set_manual_thread_url(
                Path(("search".into(), 2)),
                State(pool.clone()),
                Json(ManualThreadUrlInput {
                    url: "https://example.org/threads/nope.2/".into()
                }),
            )
            .await,
            Err(StatusCode::BAD_REQUEST)
        );

        persist_discovery(
            &pool,
            "search",
            &[ParsedThread {
                title: "Coffee (март 2026)".into(),
                canonical_url: "https://hq017.skladchik.org/threads/march.3/".into(),
                month: 3,
            }],
        )
        .await
        .unwrap();
        let Json(response) = results(Path("search".into()), State(pool.clone()))
            .await
            .unwrap();
        assert_eq!(
            response.months[1].manual_thread_url.as_deref(),
            Some("https://hq017.skladchik.org/threads/feb-updated.2/")
        );
        assert_eq!(response.months[2].threads.len(), 1);
        assert!(response.months[2].manual_thread_url.is_none());
        let Json(other) = results(Path("other-search".into()), State(pool.clone()))
            .await
            .unwrap();
        assert!(other.months[1].manual_thread_url.is_none());

        assert_eq!(
            remove_manual_thread_url(Path(("search".into(), 2)), State(pool.clone())).await,
            Ok(StatusCode::NO_CONTENT)
        );
        let Json(response) = results(Path("search".into()), State(pool.clone()))
            .await
            .unwrap();
        assert!(response.months[1].manual_thread_url.is_none());
        crate::test_support::cleanup(pool, path).await;
    }

    #[test]
    fn ignores_titles_without_a_matching_month_and_year() {
        let html = include_str!("../tests/fixtures/forum-search/results.html");
        let page = parse_search_page(html, "https://forum.example", 2025).unwrap();
        let titles = page
            .threads
            .iter()
            .map(|thread| thread.title.as_str())
            .collect::<Vec<_>>();
        assert_eq!(titles, vec!["Складчина «Прошлый год» (декабрь 2025)"]);
        assert_eq!(page.threads[0].month, 12);
    }

    #[test]
    fn builds_title_only_date_sorted_search_form_with_year() {
        let values = url::form_urlencoded::parse(
            search_form_body(" средство немассовой информации ", 2026).as_bytes(),
        )
        .into_owned()
        .collect::<std::collections::HashMap<_, _>>();
        assert_eq!(
            values.get("keywords").map(String::as_str),
            Some("средство немассовой информации 2026")
        );
        assert_eq!(values.get("order").map(String::as_str), Some("date"));
        assert_eq!(values.get("title_only").map(String::as_str), Some("1"));
    }

    #[test]
    fn accepts_an_empty_results_page_and_rejects_malformed_pages() {
        let empty = include_str!("../tests/fixtures/forum-search/empty.html");
        let page = parse_search_page(empty, "https://forum.example", 2026).unwrap();
        assert!(page.threads.is_empty());
        assert!(page.next.is_none());

        let malformed = include_str!("../tests/fixtures/forum-search/malformed.html");
        assert!(parse_search_page(malformed, "https://forum.example", 2026).is_err());
    }

    #[test]
    fn decodes_entities_and_ignores_post_rows_and_duplicate_links() {
        let html = r#"
        <ol class="searchResultsList">
          <li id="post-1" class="searchResult post primaryContent">
            <h3 class="title"><a href="posts/1/">Пост &quot;без темы&quot;</a></h3>
          </li>
          <li id="thread-1" class="searchResult thread primaryContent">
            <h3 class="title"><a href="threads/one.1/"><em class="highlight">Складчина</em> &amp; друзья (май 2026)</a></h3>
          </li>
          <li id="thread-2" class="searchResult thread primaryContent">
            <h3 class="title"><a href="threads/one.1/">Складчина &amp; друзья (май 2026)</a></h3>
          </li>
        </ol>
        "#;
        let page = parse_search_page(html, "https://forum.example", 2026).unwrap();
        assert_eq!(page.threads.len(), 1);
        assert_eq!(page.threads[0].title, "Складчина & друзья (май 2026)");
        assert_eq!(page.threads[0].month, 5);
        assert_eq!(
            page.threads[0].canonical_url,
            "https://forum.example/threads/one.1/"
        );
    }

    #[tokio::test]
    async fn search_api_validates_associations_and_preserves_feed_hierarchy() {
        let (pool, path) = crate::test_support::database().await;
        insert_feed(&pool, "feed-1", "First", true).await;
        insert_feed(&pool, "feed-2", "Second", true).await;
        insert_feed(&pool, "archived", "Archived", false).await;
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('feed-1', 2026)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('month', 'feed-1', 2026, 11, 'yandex_disk', 'https://disk.yandex.ru/d/keep')")
            .execute(&pool)
            .await
            .unwrap();
        let state = || State(pool.clone());
        let input = |feed_id: &str, term: &str, year: i64| SearchInput {
            feed_id: feed_id.into(),
            term: term.into(),
            year,
        };

        for invalid in [
            input("feed-1", "   ", 2026),
            input("feed-1", "term", 0),
            input("feed-1", "term", 10000),
        ] {
            assert_eq!(
                create(state(), Json(invalid)).await.err(),
                Some(StatusCode::BAD_REQUEST)
            );
        }
        assert_eq!(
            create(state(), Json(input("missing", "term", 2026)))
                .await
                .err(),
            Some(StatusCode::NOT_FOUND)
        );
        assert_eq!(
            create(state(), Json(input("archived", "term", 2026)))
                .await
                .err(),
            Some(StatusCode::BAD_REQUEST)
        );

        let (status, Json(search)) = create(state(), Json(input("feed-1", "  term  ", 2026)))
            .await
            .unwrap();
        assert_eq!(status, StatusCode::CREATED);
        assert_eq!(search.term, "term");
        assert_eq!(search.feed_name, "First");

        assert_eq!(
            create(state(), Json(input("feed-1", "other", 2026)))
                .await
                .err(),
            Some(StatusCode::CONFLICT)
        );
        let (_, Json(feed_first_2027)) =
            create(state(), Json(input("feed-1", "second year", 2027)))
                .await
                .unwrap();
        let (_, Json(second)) = create(state(), Json(input("feed-2", "second", 2027)))
            .await
            .unwrap();
        assert_eq!(
            update(
                Path(search.id.clone()),
                state(),
                Json(input("feed-1", "term", 2027)),
            )
            .await
            .err(),
            Some(StatusCode::CONFLICT)
        );

        persist_discovery(
            &pool,
            &search.id,
            &[ParsedThread {
                title: "Old result (декабрь 2026)".into(),
                canonical_url: "https://forum.example/threads/old.1/".into(),
                month: 12,
            }],
        )
        .await
        .unwrap();

        let Json(updated) = update(
            Path(search.id.clone()),
            state(),
            Json(input("feed-1", "updated term", 2028)),
        )
        .await
        .unwrap();
        assert_eq!(updated.term, "updated term");
        assert_eq!(updated.year, 2028);
        assert_eq!(updated.feed_id, "feed-1");
        let stale_results: i64 =
            sqlx::query_scalar("SELECT COUNT(*) FROM discovered_threads WHERE search_id=?")
                .bind(&search.id)
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(stale_results, 0);
        assert_eq!(updated.last_result, None);

        let Json(listed) = list(state()).await.unwrap();
        assert_eq!(listed.len(), 3);
        assert_eq!(listed[0].feed_id, "feed-1");
        assert_eq!(listed[0].id, search.id);
        assert_eq!(listed[1].id, feed_first_2027.id);
        assert_eq!(listed[2].id, second.id);

        assert_eq!(
            remove(Path(search.id), state()).await,
            StatusCode::NO_CONTENT
        );
        assert_eq!(
            remove(Path("missing".into()), state()).await,
            StatusCode::NOT_FOUND
        );
        let month: String =
            sqlx::query_scalar("SELECT source_url FROM feed_months WHERE id='month'")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(month, "https://disk.yandex.ru/d/keep");
        let year_count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM feed_years")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(year_count, 1);

        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn repeated_discovery_upserts_and_failed_checks_keep_history() {
        let (pool, path) = crate::test_support::database().await;
        insert_feed(&pool, "feed", "Feed", true).await;
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('feed', 2026)")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('linked-november', 'feed', 2026, 11, 'yandex_disk', 'https://disk.yandex.ru/d/november')")
            .execute(&pool)
            .await
            .unwrap();
        insert_search(&pool, "search", "feed", "term", 2026).await;

        let first = vec![
            ParsedThread {
                title: "December one".into(),
                canonical_url: "https://forum.example/threads/one.1/".into(),
                month: 12,
            },
            ParsedThread {
                title: "March one".into(),
                canonical_url: "https://forum.example/threads/two.2/".into(),
                month: 3,
            },
        ];
        persist_discovery(&pool, "search", &first).await.unwrap();
        let first_seen: String = sqlx::query_scalar(
            "SELECT first_seen_at FROM discovered_threads WHERE canonical_url='https://forum.example/threads/one.1/'",
        )
        .fetch_one(&pool)
        .await
        .unwrap();

        let second = vec![
            ParsedThread {
                title: "December one renamed".into(),
                canonical_url: "https://forum.example/threads/one.1/".into(),
                month: 12,
            },
            ParsedThread {
                title: "December two".into(),
                canonical_url: "https://forum.example/threads/three.3/".into(),
                month: 12,
            },
        ];
        persist_discovery(&pool, "search", &second).await.unwrap();
        let rows: Vec<(String, i64, String)> = sqlx::query_as(
            "SELECT title, month, first_seen_at FROM discovered_threads WHERE search_id='search' ORDER BY canonical_url",
        )
        .fetch_all(&pool)
        .await
        .unwrap();
        assert_eq!(rows.len(), 3);
        assert_eq!(rows[0].0, "December one renamed");
        assert_eq!(rows[0].1, 12);
        assert_eq!(rows[0].2, first_seen);
        assert_eq!(rows[1].0, "December two");
        assert_eq!(rows[2].0, "March one");

        let Json(results) = results(Path("search".into()), State(pool.clone()))
            .await
            .unwrap();
        assert_eq!(results.months.len(), 12);
        assert!(results.months[10].source_linked);
        assert!(!results.months[2].source_linked);
        assert_eq!(results.months[2].month, 3);
        assert_eq!(results.months[2].threads.len(), 1);
        assert_eq!(results.months[11].month, 12);
        assert_eq!(results.months[11].threads.len(), 2);
        assert!(results.months[0].threads.is_empty());

        record_failure(&pool, "search", "forum unavailable").await;
        let count: i64 =
            sqlx::query_scalar("SELECT COUNT(*) FROM discovered_threads WHERE search_id='search'")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(count, 3);
        let (result, error): (Option<String>, Option<String>) =
            sqlx::query_as("SELECT last_result, last_error FROM feed_searches WHERE id='search'")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(result.as_deref(), Some("failure"));
        assert_eq!(error.as_deref(), Some("forum unavailable"));

        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn discovery_settings_default_validate_and_persist() {
        let (pool, path) = crate::test_support::database().await;
        let state = || State(pool.clone());
        let Json(default) = get_settings(state()).await.unwrap();
        assert_eq!(default.interval_seconds, 3600);

        let Json(saved) = set_settings(
            state(),
            Json(ForumDiscoverySettings {
                interval_seconds: 120,
            }),
        )
        .await
        .unwrap();
        assert_eq!(saved.interval_seconds, 120);
        assert_eq!(get_settings(state()).await.unwrap().0.interval_seconds, 120);

        for invalid in [0, -1, 59, MAX_DISCOVERY_INTERVAL_SECONDS + 1] {
            assert_eq!(
                set_settings(
                    state(),
                    Json(ForumDiscoverySettings {
                        interval_seconds: invalid,
                    }),
                )
                .await
                .err(),
                Some(StatusCode::BAD_REQUEST)
            );
        }
        assert_eq!(get_settings(state()).await.unwrap().0.interval_seconds, 120);

        crate::test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn global_discovery_claims_only_due_runs_with_configured_searches() {
        use chrono::TimeZone;

        let (pool, path) = crate::test_support::database().await;
        let now = Utc.with_ymd_and_hms(2026, 11, 29, 12, 0, 0).unwrap();
        assert!(
            claim_due_discovery(&pool, now, 3600)
                .await
                .unwrap()
                .is_empty()
        );

        insert_feed(&pool, "feed", "Feed", true).await;
        insert_search(&pool, "search", "feed", "term", 2026).await;
        insert_feed(&pool, "archived", "Archived", false).await;
        insert_search(&pool, "archived-search", "archived", "term", 2026).await;

        assert_eq!(
            claim_due_discovery(&pool, now, 3600).await.unwrap(),
            vec!["search".to_owned()]
        );
        assert!(
            claim_due_discovery(&pool, now + ChronoDuration::seconds(3599), 3600)
                .await
                .unwrap()
                .is_empty()
        );
        assert_eq!(
            claim_due_discovery(&pool, now + ChronoDuration::seconds(3600), 3600)
                .await
                .unwrap(),
            vec!["search".to_owned()]
        );
        let jobs: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM refresh_jobs")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(jobs, 0, "forum discovery must not queue cloud refreshes");

        crate::test_support::cleanup(pool, path).await;
    }

    #[test]
    fn interval_parser_and_month_helpers_reject_ambiguous_values() {
        assert!(!valid_interval(0));
        assert!(valid_interval(60));
        assert!(valid_interval(MAX_DISCOVERY_INTERVAL_SECONDS));
        assert!(!valid_interval(MAX_DISCOVERY_INTERVAL_SECONDS + 1));
        assert_eq!(month_from_title("Складчина (декабрь 2026)", 2026), Some(12));
        assert_eq!(month_from_title("Складчина (декабрь 2025)", 2026), None);
        assert_eq!(month_from_title("Складчина без месяца 2026", 2026), None);
        assert_eq!(
            month_from_title("Складчина 9 декабря 2026 - 8 января 2027", 2027),
            Some(1)
        );
    }
}
