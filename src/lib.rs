#![cfg_attr(
    test,
    allow(
        clippy::unwrap_used,
        clippy::expect_used,
        clippy::panic,
        clippy::too_many_lines,
        clippy::cognitive_complexity
    )
)]

pub mod auth;
pub mod db;
pub mod export;
pub mod feed_api;
pub mod forum_search;
pub mod logging;
pub mod pdf_processing;
pub mod providers;
pub mod proxy;
pub mod proxy_settings;
pub mod rss;
pub mod scheduler;

#[cfg(test)]
mod test_support;
