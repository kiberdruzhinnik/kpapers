pub const MIN_DISCOVERY_INTERVAL_SECONDS: i64 = 60;
pub const MAX_DISCOVERY_INTERVAL_SECONDS: i64 = 7 * 24 * 60 * 60;

pub fn valid_feed_input(display_name: &str, refresh_interval_seconds: Option<i64>) -> bool {
    !display_name.trim().is_empty() && refresh_interval_seconds.is_none_or(|seconds| seconds > 0)
}

pub fn valid_year(year: i64) -> bool {
    (1..=9999).contains(&year)
}

pub fn valid_month(month: i64) -> bool {
    (1..=12).contains(&month)
}

pub fn valid_search_input(term: &str, year: i64) -> bool {
    !term.trim().is_empty() && valid_year(year)
}

pub fn valid_discovery_interval(seconds: i64) -> bool {
    (MIN_DISCOVERY_INTERVAL_SECONDS..=MAX_DISCOVERY_INTERVAL_SECONDS).contains(&seconds)
}

pub fn valid_promotion_override(value: Option<&str>) -> bool {
    value.is_none_or(|value| matches!(value, "include" | "exclude"))
}

pub fn valid_manual_thread_url(value: &str) -> bool {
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

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn feed_input_accepts_nonblank_names_and_positive_intervals() {
        assert!(valid_feed_input(" Ada ", None));
        assert!(valid_feed_input("Ada", Some(1)));
        assert!(valid_feed_input("Ada", Some(86_400)));
        assert!(!valid_feed_input(" \t\n ", None));
        assert!(!valid_feed_input("", Some(3600)));
        assert!(!valid_feed_input("Ada", Some(0)));
        assert!(!valid_feed_input("Ada", Some(-1)));
    }

    #[test]
    fn year_and_month_ranges_match_the_calendar() {
        assert!(valid_year(1));
        assert!(valid_year(2026));
        assert!(valid_year(9999));
        for invalid in [i64::MIN, -1, 0, 10_000, i64::MAX] {
            assert!(!valid_year(invalid), "{invalid}");
        }
        assert!(valid_month(1));
        assert!(valid_month(12));
        for invalid in [i64::MIN, -1, 0, 13, i64::MAX] {
            assert!(!valid_month(invalid), "{invalid}");
        }
    }

    #[test]
    fn search_input_requires_a_term_and_supported_year() {
        assert!(valid_search_input(" coffee ", 2026));
        assert!(valid_search_input("coffee", 1));
        assert!(valid_search_input("coffee", 9999));
        assert!(!valid_search_input("", 2026));
        assert!(!valid_search_input(" \t\n ", 2026));
        assert!(!valid_search_input("coffee", 0));
        assert!(!valid_search_input("coffee", 10_000));
    }

    #[test]
    fn discovery_interval_stays_within_bounds() {
        assert!(valid_discovery_interval(60));
        assert!(valid_discovery_interval(3600));
        assert!(valid_discovery_interval(MAX_DISCOVERY_INTERVAL_SECONDS));
        for invalid in [
            i64::MIN,
            -1,
            0,
            59,
            MAX_DISCOVERY_INTERVAL_SECONDS + 1,
            i64::MAX,
        ] {
            assert!(!valid_discovery_interval(invalid), "{invalid}");
        }
    }

    #[test]
    fn promotion_override_accepts_only_supported_values() {
        assert!(valid_promotion_override(None));
        assert!(valid_promotion_override(Some("include")));
        assert!(valid_promotion_override(Some("exclude")));
        for invalid in [
            Some(""),
            Some("automatic"),
            Some("publish"),
            Some("INCLUDE"),
        ] {
            assert!(!valid_promotion_override(invalid), "{invalid:?}");
        }
    }

    #[test]
    fn manual_thread_urls_accept_only_skladchik_thread_links() {
        assert!(valid_manual_thread_url(
            "https://hq017.skladchik.org/threads/topic.123/"
        ));
        assert!(valid_manual_thread_url(
            "https://v32.skladchik.org/threads/topic.123/"
        ));
        assert!(valid_manual_thread_url(
            "https://skladchik.org/threads/topic.123/"
        ));
        for invalid in [
            "http://hq017.skladchik.org/threads/topic.123/",
            "https://example.org/threads/topic.123/",
            "https://hq017.skladchik.org/search/123/",
            "https://hq017.skladchik.org/threads/",
            "https://hq017.skladchik.org/threads//",
            "https://user@hq017.skladchik.org/threads/topic.123/",
            "https://user:pass@hq017.skladchik.org/threads/topic.123/",
            "not a url",
        ] {
            assert!(!valid_manual_thread_url(invalid), "{invalid}");
        }
    }
}
