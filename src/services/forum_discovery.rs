use chrono::{DateTime, Duration as ChronoDuration, Utc};
use sqlx::SqlitePool;
use std::{
    collections::HashSet,
    sync::{Mutex, OnceLock},
    time::Duration,
};

use crate::{
    forum_search::{ParsedThread, fetch_search},
    repositories::{
        forum_searches::{self, DiscoveredThreadInput},
        settings,
    },
};

const DEFAULT_DISCOVERY_INTERVAL_SECONDS: i64 = 3600;
const SEARCH_TIMEOUT_SECONDS: u64 = 90;
pub(crate) const INTERVAL_SETTING: &str = "forum_discovery_interval_seconds";
const LAST_DISCOVERY_SETTING: &str = "forum_discovery_last_attempt_at";

pub(crate) async fn discovery_interval(pool: &SqlitePool) -> Result<i64, sqlx::Error> {
    let raw = settings::get(pool, INTERVAL_SETTING).await?;
    Ok(raw
        .and_then(|value| value.parse::<i64>().ok())
        .filter(|value| crate::domain::valid_discovery_interval(*value))
        .unwrap_or(DEFAULT_DISCOVERY_INTERVAL_SECONDS))
}

fn discovery_due(last_attempt: Option<DateTime<Utc>>, now: DateTime<Utc>, interval: i64) -> bool {
    last_attempt.is_none_or(|last| now >= last + ChronoDuration::seconds(interval))
}

/// Claim one global discovery run when the configured interval has elapsed.
///
/// The global last-attempt marker is written only when at least one configured
/// search is due, so an empty workspace does not record meaningless runs.
pub(crate) async fn claim_due_discovery(
    pool: &SqlitePool,
    now: DateTime<Utc>,
    interval: i64,
) -> Result<Vec<String>, sqlx::Error> {
    let last_attempt = settings::get(pool, LAST_DISCOVERY_SETTING)
        .await?
        .and_then(|value| DateTime::parse_from_rfc3339(&value).ok())
        .map(|value| value.with_timezone(&Utc));
    if !discovery_due(last_attempt, now, interval) {
        return Ok(Vec::new());
    }
    let search_ids = forum_searches::due_ids(pool).await?;
    if search_ids.is_empty() {
        return Ok(search_ids);
    }
    settings::set(pool, LAST_DISCOVERY_SETTING, &now.to_rfc3339()).await?;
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
    let target = forum_searches::target(pool, search_id)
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
    let rows = threads
        .iter()
        .map(|thread| DiscoveredThreadInput {
            title: &thread.title,
            canonical_url: &thread.canonical_url,
            month: thread.month,
        })
        .collect::<Vec<_>>();
    forum_searches::persist_discovery(pool, search_id, &rows, &Utc::now().to_rfc3339()).await
}

pub(crate) async fn record_failure(pool: &SqlitePool, search_id: &str, error: &str) {
    let now = Utc::now().to_rfc3339();
    let _ =
        forum_searches::record_failure(pool, search_id, &now, &truncate_error(error.to_owned()))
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
