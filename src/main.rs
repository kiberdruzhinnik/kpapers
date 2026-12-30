#![cfg_attr(
    test,
    allow(
        clippy::unwrap_used,
        clippy::expect_used,
        clippy::panic,
        clippy::too_many_lines
    )
)]

use axum::{
    Extension, Json, Router, middleware,
    routing::{delete, get, post, put},
};
use kpapers_api::{
    auth, config::AppConfig, db, export, feed_api, forum_search, logging, proxy, proxy_settings,
    rss, scheduler,
};
use std::{net::SocketAddr, process::ExitCode};

#[tokio::main]
async fn main() -> ExitCode {
    let mut args = std::env::args().skip(1);
    if args.any(|arg| arg == "--hash-password") {
        return match hash_password() {
            Ok(()) => ExitCode::SUCCESS,
            Err(error) => {
                eprintln!("kpapers-api: {error}");
                ExitCode::FAILURE
            }
        };
    }
    if std::env::args().any(|arg| arg == "--healthcheck") {
        return match healthcheck().await {
            Ok(()) => ExitCode::SUCCESS,
            Err(error) => {
                eprintln!("kpapers-api: {error}");
                ExitCode::FAILURE
            }
        };
    }

    logging::init();
    match serve().await {
        Ok(()) => ExitCode::SUCCESS,
        Err(error) => {
            logging::initialization_failed(error.as_ref());
            ExitCode::FAILURE
        }
    }
}

fn hash_password() -> Result<(), String> {
    use argon2::password_hash::{PasswordHasher, SaltString};
    let mut password = String::new();
    std::io::stdin()
        .read_line(&mut password)
        .map_err(|error| format!("could not read password: {error}"))?;
    let password = password.trim_end();
    if password.is_empty() {
        return Err("password must not be empty".to_owned());
    }
    let salt = SaltString::generate(&mut rand::rngs::OsRng);
    let hash = argon2::Argon2::default()
        .hash_password(password.as_bytes(), &salt)
        .map_err(|error| format!("could not hash password: {error}"))?
        .to_string();
    println!("{hash}");
    Ok(())
}

async fn healthcheck() -> Result<(), String> {
    let url = AppConfig::from_env().healthcheck_url;
    let response = reqwest::get(&url)
        .await
        .map_err(|error| format!("health check request failed: {error}"))?;
    if !response.status().is_success() {
        return Err(format!(
            "API health check failed with status {}",
            response.status()
        ));
    }
    Ok(())
}

async fn serve() -> Result<(), Box<dyn std::error::Error>> {
    let config = AppConfig::initialize_runtime();
    proxy::validate_setting(&config.proxy_url)
        .map_err(|error| std::io::Error::other(format!("invalid KPAPERS_PROXY_URL: {error}")))?;
    let pool = db::connect_and_migrate(&config.database_url).await?;
    tokio::spawn(scheduler::run(pool.clone()));
    let auth = auth::AuthConfig::from_config(config)?;

    let app = app(pool, auth);
    let address = SocketAddr::from(([0, 0, 0, 0], 8080));
    let listener = tokio::net::TcpListener::bind(address).await?;

    logging::started(address);
    axum::serve(listener, app).await?;
    Ok(())
}

fn app(pool: sqlx::SqlitePool, auth: auth::AuthConfig) -> Router {
    Router::new()
        .route("/healthz", get(health))
        .route("/api/login", post(auth::login))
        .route("/api/management/login", post(auth::login))
        .route("/feeds/{feed_id}", get(rss::render))
        .route("/documents/{document_id}/download", get(rss::download))
        .merge(management_routes())
        .layer(Extension(auth))
        .layer(middleware::from_fn(logging::request_log))
        .with_state(pool)
}

fn management_routes() -> Router<sqlx::SqlitePool> {
    management_search_routes()
        .merge(management_feed_routes())
        .route_layer(middleware::from_fn(auth::require_session))
}

fn management_search_routes() -> Router<sqlx::SqlitePool> {
    Router::new()
        .route(
            "/api/management/session",
            get(management_session).delete(auth::logout),
        )
        .route("/api/management/overview", get(feed_api::overview_summary))
        .route(
            "/api/management/searches",
            get(forum_search::list).post(forum_search::create),
        )
        .route(
            "/api/management/searches/{id}",
            put(forum_search::update).delete(forum_search::remove),
        )
        .route(
            "/api/management/searches/{id}/results",
            get(forum_search::results),
        )
        .route(
            "/api/management/searches/{id}/months/{month}/manual-url",
            put(forum_search::set_manual_thread_url).delete(forum_search::remove_manual_thread_url),
        )
        .route(
            "/api/management/searches/{id}/discover",
            post(forum_search::discover),
        )
        .route(
            "/api/management/settings/forum-discovery",
            get(forum_search::get_settings).put(forum_search::set_settings),
        )
}

fn management_feed_routes() -> Router<sqlx::SqlitePool> {
    Router::new()
        .route(
            "/api/management/settings/proxy",
            get(proxy_settings::get_global)
                .put(proxy_settings::set_global)
                .delete(proxy_settings::clear_global),
        )
        .route(
            "/api/management/feeds/{feed_id}/proxy",
            get(proxy_settings::get_feed).put(proxy_settings::set_feed),
        )
        .route(
            "/api/management/review-queue",
            get(feed_api::list_review_queue),
        )
        .route(
            "/api/management/feeds",
            get(feed_api::list).post(feed_api::create),
        )
        .route(
            "/api/management/feeds/{id}",
            put(feed_api::update).delete(feed_api::deactivate),
        )
        .route(
            "/api/management/feeds/{id}/archive",
            post(feed_api::archive_feed),
        )
        .route(
            "/api/management/feeds/{id}/restore",
            post(feed_api::restore_feed),
        )
        .route(
            "/api/management/feeds/{id}/permanent",
            delete(feed_api::permanently_delete_feed),
        )
        .route(
            "/api/management/feeds/{feed_id}/refresh",
            post(feed_api::force_feed_refresh),
        )
        .route(
            "/api/management/feeds/{feed_id}/export",
            get(export::export_feed),
        )
        .route(
            "/api/management/feeds/{feed_id}/years",
            get(feed_api::list_years).post(feed_api::create_year),
        )
        .route(
            "/api/management/feeds/{feed_id}/years/{year}",
            delete(feed_api::permanently_delete_year),
        )
        .route(
            "/api/management/feeds/{feed_id}/years/{year}/archive",
            post(feed_api::archive_year),
        )
        .route(
            "/api/management/feeds/{feed_id}/years/{year}/restore",
            post(feed_api::restore_year),
        )
        .route(
            "/api/management/feeds/{feed_id}/years/{year}/refresh",
            post(feed_api::force_year_refresh),
        )
        .route(
            "/api/management/feeds/{feed_id}/years/{year}/export",
            get(export::export_year),
        )
        .merge(management_month_routes())
}

fn management_month_routes() -> Router<sqlx::SqlitePool> {
    Router::new()
        .route(
            "/api/management/feeds/{feed_id}/years/{year}/months",
            get(feed_api::list_months),
        )
        .route(
            "/api/management/feeds/{feed_id}/years/{year}/months/{month}",
            put(feed_api::create_month),
        )
        .route(
            "/api/management/months/{month_id}/documents",
            get(feed_api::list_documents),
        )
        .route(
            "/api/management/months/{month_id}/export",
            get(export::export_month),
        )
        .route(
            "/api/management/months/{month_id}",
            delete(feed_api::permanently_delete_month),
        )
        .route(
            "/api/management/months/{month_id}/archive",
            post(feed_api::archive_month),
        )
        .route(
            "/api/management/months/{month_id}/restore",
            post(feed_api::restore_month),
        )
        .route(
            "/api/management/months/{month_id}/discover",
            post(feed_api::discover_month),
        )
        .route(
            "/api/management/months/{month_id}/refresh",
            post(feed_api::force_month_refresh),
        )
        .route(
            "/api/management/documents/{document_id}/promotion",
            put(feed_api::set_promotion_override),
        )
        .route(
            "/api/management/documents/{document_id}/extract",
            post(feed_api::extract_document),
        )
        .route(
            "/api/management/documents/{document_id}/source",
            get(rss::review_download),
        )
}

async fn health() -> Json<HealthResponse> {
    Json(HealthResponse { status: "ok" })
}

async fn management_session() -> Json<HealthResponse> {
    Json(HealthResponse {
        status: "authenticated",
    })
}

#[derive(serde::Serialize)]
struct HealthResponse {
    status: &'static str,
}

#[cfg(test)]
mod router_contract;

#[cfg(test)]
mod test_support;

#[cfg(test)]
mod tests {
    use super::*;
    use axum::{
        body::{Body, to_bytes},
        http::{Request, StatusCode, header},
    };
    use base64::{Engine, engine::general_purpose::STANDARD};
    use std::collections::BTreeMap;
    use tower::ServiceExt;

    #[derive(serde::Serialize)]
    struct BaselineHttpRecord {
        id: String,
        method: String,
        path: String,
        status: u16,
        headers: BTreeMap<String, String>,
        body_base64: String,
    }

    async fn capture_baseline_response(
        app: &Router,
        id: &str,
        method: axum::http::Method,
        path: &str,
        cookie: Option<&str>,
        body: Option<Vec<u8>>,
    ) -> BaselineHttpRecord {
        let mut builder = Request::builder().method(method.clone()).uri(path);
        if let Some(cookie) = cookie {
            builder = builder.header(header::COOKIE, cookie);
        }
        if body.is_some() {
            builder = builder.header(header::CONTENT_TYPE, "application/json");
        }
        let request = builder
            .body(body.map_or_else(|| Body::empty(), Body::from))
            .unwrap();
        let response = app.clone().oneshot(request).await.unwrap();
        let headers = response
            .headers()
            .iter()
            .filter(|(name, _)| {
                matches!(
                    name.as_str(),
                    "allow" | "content-type" | "location" | "set-cookie"
                )
            })
            .map(|(name, value)| {
                (
                    name.as_str().to_owned(),
                    value.to_str().unwrap_or("<non-utf8>").to_owned(),
                )
            })
            .collect();
        let status = response.status().as_u16();
        let bytes = to_bytes(response.into_body(), 16 * 1024 * 1024)
            .await
            .unwrap();
        BaselineHttpRecord {
            id: id.to_owned(),
            method: method.as_str().to_owned(),
            path: path.to_owned(),
            status,
            headers,
            body_base64: STANDARD.encode(bytes),
        }
    }

    fn baseline_session_cookie() -> String {
        baseline_session_cookie_with("4102444800", "YmFzZWxpbmU")
    }

    fn baseline_session_cookie_with(expires: &str, nonce: &str) -> String {
        use hmac::Mac;

        const KEY: [u8; 32] = [b't'; 32];
        let payload = format!("{expires}:{nonce}");
        let mut mac = <hmac::Hmac<sha2::Sha256> as Mac>::new_from_slice(&KEY).unwrap();
        mac.update(payload.as_bytes());
        let mut signed = payload.into_bytes();
        signed.extend_from_slice(&mac.finalize().into_bytes());
        format!(
            "kpapers_session={}",
            base64::engine::general_purpose::URL_SAFE_NO_PAD.encode(signed)
        )
    }

    fn baseline_ground_truth(records: &[BaselineHttpRecord]) -> serde_json::Value {
        use argon2::password_hash::{PasswordHasher, SaltString};
        use base64::Engine;

        let url_inputs = [
            "http://h:80",
            "https://h:443",
            "socks5://h:1080",
            "socks5://h:1081",
            "http://proxy.example:8080",
        ];
        let urls: Vec<_> = url_inputs
            .iter()
            .map(|input| {
                let url = url::Url::parse(input).unwrap();
                serde_json::json!({
                    "input": input,
                    "port": url.port(),
                    "as_str": url.as_str(),
                })
            })
            .collect();

        let proxy_inputs = [
            "http://proxy.example:8080",
            "http://alice:s3cr3t@proxy.example:8080",
            "socks5://alice:s3cr3t@proxy.example:1080",
        ];
        let proxies: Vec<_> = proxy_inputs
            .iter()
            .map(|input| {
                let proxy = proxy::ProxyUrl::parse(input).unwrap();
                serde_json::json!({
                    "input": input,
                    "sanitized": proxy.sanitized(),
                })
            })
            .collect();

        let rejection_ids = [
            "path_i64_invalid",
            "query_bool_invalid",
            "oversized_json_body",
            "trailing_slash",
            "wrong_method",
            "unknown_path",
        ];
        let rejections: Vec<_> = rejection_ids
            .iter()
            .map(|id| {
                let record = records.iter().find(|record| record.id == *id).unwrap();
                serde_json::json!({
                    "id": record.id,
                    "method": record.method,
                    "path": record.path,
                    "status": record.status,
                    "headers": record.headers,
                    "body_base64": record.body_base64,
                })
            })
            .collect();

        let passwords = ["correct horse", "wrong password", "baseline example"];
        let phc_hashes: Vec<_> = passwords
            .iter()
            .enumerate()
            .map(|(index, password)| {
                let salt_bytes = [u8::try_from(index + 1).unwrap(); 16];
                let salt = SaltString::encode_b64(&salt_bytes).unwrap();
                let hash = argon2::Argon2::default()
                    .hash_password(password.as_bytes(), &salt)
                    .unwrap()
                    .to_string();
                serde_json::json!({ "password": password, "salt": salt.as_str(), "phc": hash })
            })
            .collect();

        let sessions: Vec<_> = [
            ("4102444800", "YmFzZWxpbmU"),
            ("4102444801", "c2Vjb25k"),
            ("4102444802", "dGhpcmQ"),
        ]
        .iter()
        .map(|(expires, nonce)| {
            serde_json::json!({
                "expires": expires,
                "nonce": nonce,
                "cookie": baseline_session_cookie_with(expires, nonce),
            })
        })
        .collect();

        serde_json::json!({
            "url": urls,
            "proxy_sanitized": proxies,
            "axum_rejections": rejections,
            "argon2_phc_hashes": phc_hashes,
            "signed_kpapers_session_cookies": sessions,
            "session_signing_key_base64": base64::engine::general_purpose::URL_SAFE_NO_PAD.encode([b't'; 32]),
        })
    }

    async fn response_body(response: axum::response::Response) -> serde_json::Value {
        let bytes = to_bytes(response.into_body(), 1024 * 1024).await.unwrap();
        serde_json::from_slice(&bytes).unwrap_or(serde_json::Value::Null)
    }

    #[tokio::test]
    async fn routes_enforce_sessions_and_validate_requests_at_the_http_boundary() {
        let (pool, path) = test_support::database().await;
        let app = app(
            pool.clone(),
            auth::test_auth_config("operator", "correct horse"),
        );

        let response = app
            .clone()
            .oneshot(Request::get("/healthz").body(Body::empty()).unwrap())
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/feeds")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/overview")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/review-queue")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);

        for path in [
            "/api/management/searches",
            "/api/management/settings/forum-discovery",
        ] {
            let response = app
                .clone()
                .oneshot(Request::get(path).body(Body::empty()).unwrap())
                .await
                .unwrap();
            assert_eq!(response.status(), StatusCode::UNAUTHORIZED, "{path}");
        }

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/feeds/private/export")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
        assert!(
            to_bytes(response.into_body(), 1024)
                .await
                .unwrap()
                .is_empty()
        );

        let response = app
            .clone()
            .oneshot(
                Request::post("/api/login")
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from("{broken"))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert!(matches!(
            response.status(),
            StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
        ));

        let response = app
            .clone()
            .oneshot(
                Request::post("/api/login")
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(r#"{"username":"operator","password":"wrong"}"#))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);

        let response = app
            .clone()
            .oneshot(
                Request::post("/api/login")
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(
                        r#"{"username":"operator","password":"correct horse"}"#,
                    ))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        let cookie = response
            .headers()
            .get(header::SET_COOKIE)
            .unwrap()
            .to_str()
            .unwrap()
            .split(';')
            .next()
            .unwrap()
            .to_owned();

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/overview")
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(
            response_body(response).await,
            serde_json::json!({
                "source_folder_count": 0,
                "needs_review_count": 0,
            })
        );

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/review-queue")
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(response_body(response).await, serde_json::json!([]));

        let response = app
            .clone()
            .oneshot(
                Request::post("/api/management/feeds")
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(
                        r#"{"display_name":"Route test","description":"HTTP coverage"}"#,
                    ))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::CREATED);
        let feed = response_body(response).await;
        let feed_id = feed["id"].as_str().unwrap();

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/settings/forum-discovery")
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(
            response_body(response).await,
            serde_json::json!({ "interval_seconds": 3600 })
        );

        let response = app
            .clone()
            .oneshot(
                Request::put("/api/management/settings/forum-discovery")
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(r#"{"interval_seconds":0}"#))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::BAD_REQUEST);

        let response = app
            .clone()
            .oneshot(
                Request::put("/api/management/settings/forum-discovery")
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(r#"{"interval_seconds":120}"#))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);

        let response = app
            .clone()
            .oneshot(
                Request::post("/api/management/searches")
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(format!(
                        r#"{{"feed_id":"{feed_id}","term":"  средство  ","year":2026}}"#
                    )))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::CREATED);
        let search = response_body(response).await;
        let search_id = search["id"].as_str().unwrap();
        assert_eq!(search["term"], "средство");

        let response = app
            .clone()
            .oneshot(
                Request::post("/api/management/searches")
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(format!(
                        r#"{{"feed_id":"{feed_id}","term":"other","year":2026}}"#
                    )))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::CONFLICT);

        let response = app
            .clone()
            .oneshot(
                Request::get("/api/management/searches")
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(response_body(response).await.as_array().unwrap().len(), 1);

        let response = app
            .clone()
            .oneshot(
                Request::get(format!("/api/management/searches/{search_id}/results"))
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        let results = response_body(response).await;
        assert_eq!(results["months"].as_array().unwrap().len(), 12);
        assert!(
            results["months"]
                .as_array()
                .unwrap()
                .iter()
                .all(|month| month["threads"].as_array().unwrap().is_empty())
        );

        let response = app
            .clone()
            .oneshot(
                Request::put(format!("/api/management/searches/{search_id}"))
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(format!(
                        r#"{{"feed_id":"{feed_id}","term":"средство","year":2027}}"#
                    )))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(response_body(response).await["year"], 2027);

        let response = app
            .clone()
            .oneshot(
                Request::delete(format!("/api/management/searches/{search_id}"))
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::NO_CONTENT);

        let response = app
            .clone()
            .oneshot(
                Request::get(format!("/api/management/feeds/{feed_id}/export"))
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert_eq!(response.headers()[header::CONTENT_TYPE], "application/zip");
        assert!(
            response.headers()[header::CONTENT_DISPOSITION]
                .to_str()
                .unwrap()
                .starts_with("attachment; filename=\"Route-test.zip\"")
        );
        let bytes = to_bytes(response.into_body(), 1024 * 1024).await.unwrap();
        assert_eq!(
            zip::ZipArchive::new(std::io::Cursor::new(bytes))
                .unwrap()
                .len(),
            0
        );

        let response = app
            .clone()
            .oneshot(
                Request::post(format!("/api/management/feeds/{feed_id}/years"))
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from(r#"{"year":10000}"#))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::BAD_REQUEST);

        let response = app
            .clone()
            .oneshot(
                Request::post(format!("/api/management/feeds/{feed_id}/years"))
                    .header(header::COOKIE, &cookie)
                    .header(header::CONTENT_TYPE, "application/json")
                    .body(Body::from("{broken"))
                    .unwrap(),
            )
            .await
            .unwrap();
        assert!(matches!(
            response.status(),
            StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
        ));

        let response = app
            .clone()
            .oneshot(
                Request::get(format!(
                    "/api/management/feeds/{feed_id}/years/not-a-number/months"
                ))
                .header(header::COOKIE, &cookie)
                .body(Body::empty())
                .unwrap(),
            )
            .await
            .unwrap();
        assert!(matches!(
            response.status(),
            StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
        ));

        let response = app
            .oneshot(
                Request::post("/api/management/documents/doc/extract?force=maybe")
                    .header(header::COOKIE, &cookie)
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert!(matches!(
            response.status(),
            StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
        ));

        test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    async fn request_logging_records_completion_without_credentials_or_query_strings() {
        let (pool, path) = test_support::database().await;
        let app = app(
            pool.clone(),
            auth::test_auth_config("operator", "correct horse"),
        );

        let ((), logs) = test_support::capture_logs(async {
            let login = app
                .clone()
                .oneshot(
                    Request::post("/api/login?password=query-secret")
                        .header(header::CONTENT_TYPE, "application/json")
                        .body(Body::from(
                            r#"{"username":"operator","password":"body-secret"}"#,
                        ))
                        .unwrap(),
                )
                .await
                .unwrap();
            assert_eq!(login.status(), StatusCode::UNAUTHORIZED);

            let overview = app
                .oneshot(
                    Request::get(
                        "/api/management/overview?password=query-secret&token=query-token",
                    )
                    .header(header::COOKIE, "kpapers_session=session-secret")
                    .header(header::AUTHORIZATION, "Bearer bearer-secret")
                    .body(Body::empty())
                    .unwrap(),
                )
                .await
                .unwrap();
            assert_eq!(overview.status(), StatusCode::UNAUTHORIZED);
        })
        .await;

        let events = test_support::json_events(&logs);
        let requests: Vec<_> = events
            .iter()
            .filter(|event| event["fields"]["event"] == "http_request")
            .collect();
        assert_eq!(requests.len(), 2);
        assert_eq!(requests[0]["fields"]["method"], "POST");
        assert_eq!(requests[0]["fields"]["path"], "/api/login");
        assert_eq!(requests[1]["fields"]["method"], "GET");
        assert_eq!(requests[1]["fields"]["path"], "/api/management/overview");
        for event in requests {
            assert_eq!(event["fields"]["status"], 401);
            assert!(event["fields"]["duration_ms"].is_u64());
        }
        for secret in [
            "query-secret",
            "query-token",
            "session-secret",
            "bearer-secret",
            "body-secret",
            "?",
        ] {
            assert!(!logs.contains(secret), "log leaked {secret}: {logs}");
        }

        test_support::cleanup(pool, path).await;
    }

    #[tokio::test]
    #[ignore = "run through scripts/capture-baseline.sh to refresh Rust HTTP ground truth"]
    async fn capture_http_response_corpus() {
        use axum::http::Method;

        let output = std::path::PathBuf::from(
            std::env::var_os("KPAPERS_BASELINE_HTTP_OUTPUT")
                .expect("scripts/capture-baseline.sh sets KPAPERS_BASELINE_HTTP_OUTPUT"),
        );
        let (pool, database_path) = test_support::database().await;
        let app = app(
            pool.clone(),
            auth::test_auth_config("operator", "correct horse"),
        );
        let cookie = baseline_session_cookie();
        let mut records = Vec::new();

        let public_cases = [
            (
                "health_query_secret",
                Method::GET,
                "/healthz?password=query-secret",
                None,
                None,
            ),
            (
                "management_session_valid_cookie",
                Method::GET,
                "/api/management/session",
                Some(cookie.as_str()),
                None,
            ),
            (
                "login_invalid_json",
                Method::POST,
                "/api/login?password=query-secret",
                None,
                Some(b"{broken".to_vec()),
            ),
            (
                "management_login_invalid_json",
                Method::POST,
                "/api/management/login",
                None,
                Some(b"{broken".to_vec()),
            ),
            (
                "login_wrong_password",
                Method::POST,
                "/api/login",
                None,
                Some(br#"{"username":"operator","password":"wrong"}"#.to_vec()),
            ),
            (
                "login_valid_credentials",
                Method::POST,
                "/api/login",
                None,
                Some(br#"{"username":"operator","password":"correct horse"}"#.to_vec()),
            ),
            (
                "management_login_valid_credentials",
                Method::POST,
                "/api/management/login",
                None,
                Some(br#"{"username":"operator","password":"correct horse"}"#.to_vec()),
            ),
            (
                "public_feed_missing",
                Method::GET,
                "/feeds/missing?token=query-secret",
                None,
                None,
            ),
            (
                "public_document_download_missing",
                Method::GET,
                "/documents/missing/download",
                None,
                None,
            ),
        ];
        for (id, method, path, cookie, body) in public_cases {
            records.push(capture_baseline_response(&app, id, method, path, cookie, body).await);
        }

        // Keep this matrix aligned with `every_management_route_requires_a_valid_session` in
        // router_contract.rs. It captures the actual axum rejection response for every
        // protected method/path pair before the Go route layer replaces the Rust app.
        let protected_cases = [
            (Method::GET, "/api/management/session"),
            (Method::DELETE, "/api/management/session"),
            (Method::GET, "/api/management/overview"),
            (Method::GET, "/api/management/searches"),
            (Method::POST, "/api/management/searches"),
            (Method::PUT, "/api/management/searches/search"),
            (Method::DELETE, "/api/management/searches/search"),
            (Method::GET, "/api/management/searches/search/results"),
            (
                Method::PUT,
                "/api/management/searches/search/months/1/manual-url",
            ),
            (
                Method::DELETE,
                "/api/management/searches/search/months/1/manual-url",
            ),
            (Method::POST, "/api/management/searches/search/discover"),
            (Method::GET, "/api/management/settings/forum-discovery"),
            (Method::PUT, "/api/management/settings/forum-discovery"),
            (Method::GET, "/api/management/settings/proxy"),
            (Method::PUT, "/api/management/settings/proxy"),
            (Method::DELETE, "/api/management/settings/proxy"),
            (Method::GET, "/api/management/feeds/feed/proxy"),
            (Method::PUT, "/api/management/feeds/feed/proxy"),
            (Method::GET, "/api/management/review-queue"),
            (Method::GET, "/api/management/feeds"),
            (Method::POST, "/api/management/feeds"),
            (Method::PUT, "/api/management/feeds/feed"),
            (Method::DELETE, "/api/management/feeds/feed"),
            (Method::POST, "/api/management/feeds/feed/archive"),
            (Method::POST, "/api/management/feeds/feed/restore"),
            (Method::DELETE, "/api/management/feeds/feed/permanent"),
            (Method::POST, "/api/management/feeds/feed/refresh"),
            (Method::GET, "/api/management/feeds/feed/export"),
            (Method::GET, "/api/management/feeds/feed/years"),
            (Method::POST, "/api/management/feeds/feed/years"),
            (Method::DELETE, "/api/management/feeds/feed/years/2026"),
            (
                Method::POST,
                "/api/management/feeds/feed/years/2026/archive",
            ),
            (
                Method::POST,
                "/api/management/feeds/feed/years/2026/restore",
            ),
            (
                Method::POST,
                "/api/management/feeds/feed/years/2026/refresh",
            ),
            (Method::GET, "/api/management/feeds/feed/years/2026/export"),
            (Method::GET, "/api/management/feeds/feed/years/2026/months"),
            (
                Method::PUT,
                "/api/management/feeds/feed/years/2026/months/1",
            ),
            (Method::GET, "/api/management/months/month/documents"),
            (Method::GET, "/api/management/months/month/export"),
            (Method::DELETE, "/api/management/months/month"),
            (Method::POST, "/api/management/months/month/archive"),
            (Method::POST, "/api/management/months/month/restore"),
            (Method::POST, "/api/management/months/month/discover"),
            (Method::POST, "/api/management/months/month/refresh"),
            (Method::PUT, "/api/management/documents/doc/promotion"),
            (Method::POST, "/api/management/documents/doc/extract"),
            (Method::GET, "/api/management/documents/doc/source"),
        ];
        for (index, (method, path)) in protected_cases.into_iter().enumerate() {
            for (cookie_id, cookie) in [
                ("missing_cookie", None),
                ("forged_cookie", Some("kpapers_session=forged")),
            ] {
                let id = format!("management_{cookie_id}_{index:02}");
                records.push(
                    capture_baseline_response(
                        &app,
                        &id,
                        method.clone(),
                        path,
                        cookie,
                        Some(b"{broken".to_vec()),
                    )
                    .await,
                );
            }
        }

        let mut oversized = b"{".to_vec();
        oversized.resize((2 << 20) + 1, b' ');
        let edge_cases = [
            (
                "path_i64_invalid",
                Method::GET,
                "/api/management/feeds/feed/years/not-a-number/months",
                Some(cookie.as_str()),
                None,
            ),
            (
                "query_bool_invalid",
                Method::POST,
                "/api/management/documents/doc/extract?force=maybe",
                Some(cookie.as_str()),
                None,
            ),
            ("trailing_slash", Method::GET, "/healthz/", None, None),
            ("wrong_method", Method::POST, "/healthz", None, None),
            (
                "unknown_path",
                Method::GET,
                "/not-a-route?password=query-secret",
                None,
                None,
            ),
        ];
        for (id, method, path, cookie, body) in edge_cases {
            records.push(capture_baseline_response(&app, id, method, path, cookie, body).await);
        }
        records.push(
            capture_baseline_response(
                &app,
                "oversized_json_body",
                Method::POST,
                "/api/login",
                None,
                Some(oversized),
            )
            .await,
        );

        std::fs::write(&output, serde_json::to_vec_pretty(&records).unwrap())
            .expect("write HTTP baseline corpus");

        let ground_truth_output = std::path::PathBuf::from(
            std::env::var_os("KPAPERS_BASELINE_GROUND_TRUTH_OUTPUT")
                .expect("scripts/capture-baseline.sh sets KPAPERS_BASELINE_GROUND_TRUTH_OUTPUT"),
        );
        let ground_truth = baseline_ground_truth(&records);
        std::fs::write(
            ground_truth_output,
            serde_json::to_vec_pretty(&ground_truth).unwrap(),
        )
        .expect("write Rust ground-truth vectors");

        sqlx::query("INSERT INTO feeds (id, slug, display_name, description) VALUES (?, ?, ?, ?)")
            .bind("baseline-feed")
            .bind("baseline-feed")
            .bind("Baseline feed")
            .bind("Ground-truth SQLite fixture")
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES (?, ?)")
            .bind("baseline-feed")
            .bind(2026_i64)
            .execute(&pool)
            .await
            .unwrap();
        sqlx::query(
            "INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) \
             VALUES (?, ?, ?, ?, ?, ?)",
        )
        .bind("baseline-month")
        .bind("baseline-feed")
        .bind(2026_i64)
        .bind(1_i64)
        .bind("yandex_disk")
        .bind("https://disk.yandex.ru/d/baseline")
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO source_documents \
             (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, \
              publication_date, extraction_status) \
             VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
        )
        .bind("baseline-document")
        .bind("baseline-month")
        .bind("/baseline.pdf")
        .bind("baseline.pdf")
        .bind("https://fixture.invalid/baseline.pdf")
        .bind("source-fingerprint-v1")
        .bind(4096_i64)
        .bind("2026-01-15")
        .bind("success")
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO cached_content \
             (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) \
             VALUES (?, ?, ?, ?, ?, ?)",
        )
        .bind("baseline-document")
        .bind("cached-fingerprint-v1")
        .bind("Baseline extracted text")
        .bind("Baseline first page")
        .bind("<p>Baseline extracted text</p>")
        .bind(2_i64)
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query("INSERT INTO application_settings (key, value) VALUES (?, ?)")
            .bind("baseline-setting")
            .bind("preserved")
            .execute(&pool)
            .await
            .unwrap();

        let sqlite_output = std::path::PathBuf::from(
            std::env::var_os("KPAPERS_BASELINE_SQLITE_OUTPUT")
                .expect("scripts/capture-baseline.sh sets KPAPERS_BASELINE_SQLITE_OUTPUT"),
        );
        pool.close().await;
        std::fs::copy(&database_path, sqlite_output).expect("write Rust-migrated SQLite fixture");
        test_support::cleanup(pool, database_path).await;
    }
}
