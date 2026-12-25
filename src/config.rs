use std::ffi::OsString;
use std::fmt;
use std::{borrow::Cow, sync::OnceLock};

pub const DEFAULT_DATABASE_URL: &str = "sqlite://kpapers.db?mode=rwc";
pub const DEFAULT_MAX_PDF_BYTES: usize = 25 * 1024 * 1024;
pub const DEFAULT_PUBLIC_BASE_URL: &str = "http://localhost";
pub const DEFAULT_CURRENT_MONTH_REFRESH_SECONDS: i64 = 3600;
pub const DEFAULT_HEALTHCHECK_URL: &str = "http://127.0.0.1:8080/healthz";
pub const DEFAULT_OPERATOR_USERNAME: &str = "operator";

#[derive(Clone, PartialEq, Eq)]
pub enum EnvValue {
    NotPresent,
    NotUnicode,
    Value(String),
}

impl EnvValue {
    pub fn as_str(&self) -> Option<&str> {
        match self {
            Self::Value(value) => Some(value),
            Self::NotPresent | Self::NotUnicode => None,
        }
    }
}

impl fmt::Debug for EnvValue {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::NotPresent => f.write_str("NotPresent"),
            Self::NotUnicode => f.write_str("NotUnicode"),
            Self::Value(_) => f.write_str("Value([redacted])"),
        }
    }
}

#[derive(Clone)]
pub struct AppConfig {
    pub database_url: String,
    pub max_pdf_bytes: usize,
    pub public_base_url: String,
    pub current_month_refresh_seconds: i64,
    pub healthcheck_url: String,
    pub e2e_fixture_mode: bool,
    pub e2e_fixture_dir: Option<OsString>,
    pub proxy_url: EnvValue,
    pub operator_username: String,
    pub operator_password_hash: EnvValue,
    pub session_signing_key: EnvValue,
    pub cookie_secure: bool,
}

static RUNTIME_CONFIG: OnceLock<AppConfig> = OnceLock::new();

impl AppConfig {
    pub fn initialize_runtime() -> &'static Self {
        RUNTIME_CONFIG.get_or_init(Self::from_env)
    }

    pub(crate) fn runtime() -> Cow<'static, Self> {
        RUNTIME_CONFIG
            .get()
            .map_or_else(|| Cow::Owned(Self::from_env()), Cow::Borrowed)
    }

    pub fn from_env() -> Self {
        Self::from_lookup(|name| std::env::var_os(name))
    }

    pub fn from_lookup(lookup: impl Fn(&str) -> Option<OsString>) -> Self {
        let database_url =
            string_or_default(env_value(&lookup, "DATABASE_URL"), DEFAULT_DATABASE_URL);
        let max_pdf_value = env_value(&lookup, "MAX_PDF_BYTES");
        let max_pdf_bytes = max_pdf_value
            .as_str()
            .and_then(|value| value.parse::<usize>().ok())
            .filter(|bytes| *bytes > 0)
            .unwrap_or(DEFAULT_MAX_PDF_BYTES);
        let public_base_url = string_or_default(
            env_value(&lookup, "PUBLIC_BASE_URL"),
            DEFAULT_PUBLIC_BASE_URL,
        );
        let refresh_value = env_value(&lookup, "CURRENT_MONTH_REFRESH_SECONDS");
        let current_month_refresh_seconds = positive_seconds(
            refresh_value.as_str(),
            DEFAULT_CURRENT_MONTH_REFRESH_SECONDS,
        );
        let healthcheck_url = string_or_default(
            env_value(&lookup, "HEALTHCHECK_URL"),
            DEFAULT_HEALTHCHECK_URL,
        );
        let e2e_fixture_mode = matches!(
            env_value(&lookup, "E2E_FIXTURE_MODE").as_str(),
            Some("true")
        );
        let e2e_fixture_dir = lookup("E2E_FIXTURE_DIR");
        let proxy_url = env_value(&lookup, "KPAPERS_PROXY_URL");
        let operator_username = string_or_default(
            env_value(&lookup, "OPERATOR_USERNAME"),
            DEFAULT_OPERATOR_USERNAME,
        );
        let operator_password_hash = env_value(&lookup, "OPERATOR_PASSWORD_HASH");
        let session_signing_key = env_value(&lookup, "SESSION_SIGNING_KEY");
        let cookie_secure = !matches!(env_value(&lookup, "COOKIE_SECURE").as_str(), Some("false"));
        Self {
            database_url,
            max_pdf_bytes,
            public_base_url,
            current_month_refresh_seconds,
            healthcheck_url,
            e2e_fixture_mode,
            e2e_fixture_dir,
            proxy_url,
            operator_username,
            operator_password_hash,
            session_signing_key,
            cookie_secure,
        }
    }
}

fn env_value(lookup: &impl Fn(&str) -> Option<OsString>, name: &str) -> EnvValue {
    match lookup(name) {
        None => EnvValue::NotPresent,
        Some(value) => match value.into_string() {
            Ok(value) => EnvValue::Value(value),
            Err(_) => EnvValue::NotUnicode,
        },
    }
}

fn string_or_default(value: EnvValue, default: &str) -> String {
    match value {
        EnvValue::Value(value) => value,
        EnvValue::NotPresent | EnvValue::NotUnicode => default.to_owned(),
    }
}

fn positive_seconds(value: Option<&str>, default: i64) -> i64 {
    value
        .and_then(|value| value.parse::<i64>().ok())
        .filter(|seconds| *seconds > 0)
        .unwrap_or(default)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::HashMap;

    fn config(values: &[(&str, &str)]) -> AppConfig {
        let map: HashMap<String, OsString> = values
            .iter()
            .map(|(name, value)| ((*name).to_owned(), OsString::from(value)))
            .collect();
        AppConfig::from_lookup(|name| map.get(name).cloned())
    }

    #[test]
    fn defaults_match_current_environment_rules() {
        let config = config(&[]);
        assert_eq!(config.database_url, DEFAULT_DATABASE_URL);
        assert_eq!(config.max_pdf_bytes, DEFAULT_MAX_PDF_BYTES);
        assert_eq!(config.public_base_url, DEFAULT_PUBLIC_BASE_URL);
        assert_eq!(
            config.current_month_refresh_seconds,
            DEFAULT_CURRENT_MONTH_REFRESH_SECONDS
        );
        assert_eq!(config.healthcheck_url, DEFAULT_HEALTHCHECK_URL);
        assert!(!config.e2e_fixture_mode);
        assert_eq!(config.e2e_fixture_dir, None);
        assert_eq!(config.proxy_url, EnvValue::NotPresent);
        assert_eq!(config.operator_username, DEFAULT_OPERATOR_USERNAME);
        assert_eq!(config.operator_password_hash, EnvValue::NotPresent);
        assert_eq!(config.session_signing_key, EnvValue::NotPresent);
        assert!(config.cookie_secure);
    }

    #[test]
    fn reads_current_environment_names_and_values() {
        let config = config(&[
            ("DATABASE_URL", "sqlite://test.db"),
            ("MAX_PDF_BYTES", "1024"),
            ("PUBLIC_BASE_URL", "https://example.test"),
            ("CURRENT_MONTH_REFRESH_SECONDS", "90"),
            ("HEALTHCHECK_URL", "http://health.test/healthz"),
            ("E2E_FIXTURE_MODE", "true"),
            ("E2E_FIXTURE_DIR", "/tmp/fixtures"),
            ("KPAPERS_PROXY_URL", "http://provider:secret@127.0.0.1:8080"),
            ("OPERATOR_USERNAME", "admin"),
            ("OPERATOR_PASSWORD_HASH", "hash"),
            ("SESSION_SIGNING_KEY", "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk"),
            ("COOKIE_SECURE", "false"),
        ]);
        assert_eq!(config.database_url, "sqlite://test.db");
        assert_eq!(config.max_pdf_bytes, 1024);
        assert_eq!(config.public_base_url, "https://example.test");
        assert_eq!(config.current_month_refresh_seconds, 90);
        assert_eq!(config.healthcheck_url, "http://health.test/healthz");
        assert!(config.e2e_fixture_mode);
        assert_eq!(
            config.e2e_fixture_dir,
            Some(OsString::from("/tmp/fixtures"))
        );
        assert_eq!(
            config.proxy_url.as_str(),
            Some("http://provider:secret@127.0.0.1:8080")
        );
        assert_eq!(config.operator_username, "admin");
        assert_eq!(config.operator_password_hash.as_str(), Some("hash"));
        assert_eq!(
            config.session_signing_key.as_str(),
            Some("kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk")
        );
        assert!(!config.cookie_secure);
        assert_eq!(format!("{:?}", config.proxy_url), "Value([redacted])");
    }

    #[test]
    fn invalid_size_and_refresh_values_fall_back_to_defaults() {
        for value in [
            "",
            "0",
            "-1",
            "1.5",
            "abc",
            "184467440737095516160000000000000",
        ] {
            let config = AppConfig::from_lookup(|name| match name {
                "MAX_PDF_BYTES" => Some(OsString::from(value)),
                _ => None,
            });
            assert_eq!(
                config.max_pdf_bytes, DEFAULT_MAX_PDF_BYTES,
                "MAX_PDF_BYTES={value:?}"
            );
            let config = AppConfig::from_lookup(|name| match name {
                "CURRENT_MONTH_REFRESH_SECONDS" => Some(OsString::from(value)),
                _ => None,
            });
            assert_eq!(
                config.current_month_refresh_seconds, DEFAULT_CURRENT_MONTH_REFRESH_SECONDS,
                "CURRENT_MONTH_REFRESH_SECONDS={value:?}"
            );
        }
    }

    #[test]
    fn refresh_interval_parser_uses_only_positive_integer_values() {
        assert_eq!(
            positive_seconds(Some("1"), DEFAULT_CURRENT_MONTH_REFRESH_SECONDS),
            1
        );
        assert_eq!(
            positive_seconds(Some("86400"), DEFAULT_CURRENT_MONTH_REFRESH_SECONDS),
            86400
        );
        for invalid in [
            None,
            Some(""),
            Some("0"),
            Some("-1"),
            Some("1.5"),
            Some("abc"),
            Some("9223372036854775808"),
        ] {
            assert_eq!(
                positive_seconds(invalid, DEFAULT_CURRENT_MONTH_REFRESH_SECONDS),
                DEFAULT_CURRENT_MONTH_REFRESH_SECONDS,
                "input {invalid:?}"
            );
        }
    }

    #[test]
    fn cookie_secure_is_disabled_only_by_exact_false() {
        for (value, expected) in [
            ("false", false),
            ("FALSE", true),
            ("0", true),
            ("true", true),
            (" false", true),
            ("", true),
        ] {
            assert_eq!(
                config(&[("COOKIE_SECURE", value)]).cookie_secure,
                expected,
                "COOKIE_SECURE={value:?}"
            );
        }
    }

    #[test]
    fn fixture_mode_requires_exact_true() {
        for (value, expected) in [("true", true), ("TRUE", false), ("1", false), ("", false)] {
            assert_eq!(
                config(&[("E2E_FIXTURE_MODE", value)]).e2e_fixture_mode,
                expected,
                "E2E_FIXTURE_MODE={value:?}"
            );
        }
    }

    #[cfg(unix)]
    #[test]
    fn non_unicode_values_follow_existing_fallbacks() {
        use std::os::unix::ffi::OsStringExt;

        let bad = OsString::from_vec(vec![0xff]);
        let config = AppConfig::from_lookup(|name| match name {
            "DATABASE_URL"
            | "PUBLIC_BASE_URL"
            | "HEALTHCHECK_URL"
            | "MAX_PDF_BYTES"
            | "CURRENT_MONTH_REFRESH_SECONDS"
            | "E2E_FIXTURE_MODE"
            | "E2E_FIXTURE_DIR"
            | "KPAPERS_PROXY_URL"
            | "OPERATOR_USERNAME"
            | "OPERATOR_PASSWORD_HASH"
            | "SESSION_SIGNING_KEY"
            | "COOKIE_SECURE" => Some(bad.clone()),
            _ => None,
        });
        assert_eq!(config.database_url, DEFAULT_DATABASE_URL);
        assert_eq!(config.max_pdf_bytes, DEFAULT_MAX_PDF_BYTES);
        assert_eq!(config.public_base_url, DEFAULT_PUBLIC_BASE_URL);
        assert_eq!(
            config.current_month_refresh_seconds,
            DEFAULT_CURRENT_MONTH_REFRESH_SECONDS
        );
        assert_eq!(config.healthcheck_url, DEFAULT_HEALTHCHECK_URL);
        assert!(!config.e2e_fixture_mode);
        assert_eq!(config.e2e_fixture_dir, Some(bad));
        assert_eq!(config.proxy_url, EnvValue::NotUnicode);
        assert_eq!(config.operator_username, DEFAULT_OPERATOR_USERNAME);
        assert_eq!(config.operator_password_hash, EnvValue::NotUnicode);
        assert_eq!(config.session_signing_key, EnvValue::NotUnicode);
        assert!(config.cookie_secure);
    }
}
