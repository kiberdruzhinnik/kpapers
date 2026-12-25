use super::{app, auth, test_support};
use axum::{
    Router,
    body::{Body, to_bytes},
    http::{Method, Request, StatusCode, header},
    response::Response,
};
use sqlx::SqlitePool;
use std::io::Cursor;
use tower::ServiceExt;

fn test_app(pool: &SqlitePool) -> Router {
    app(
        pool.clone(),
        auth::test_auth_config("operator", "correct horse"),
    )
}

fn request(method: Method, path: &str, cookie: Option<&str>, body: Option<&str>) -> Request<Body> {
    let mut builder = Request::builder().method(method).uri(path);
    if let Some(cookie) = cookie {
        builder = builder.header(header::COOKIE, cookie);
    }
    if let Some(body) = body {
        builder = builder.header(header::CONTENT_TYPE, "application/json");
        builder.body(Body::from(body.to_owned())).unwrap()
    } else {
        builder.body(Body::empty()).unwrap()
    }
}

async fn send(app: &Router, request: Request<Body>) -> Response {
    app.clone().oneshot(request).await.unwrap()
}

async fn assert_status(
    app: &Router,
    method: Method,
    path: &str,
    cookie: Option<&str>,
    body: Option<&str>,
    expected: StatusCode,
) -> Response {
    let response = send(app, request(method.clone(), path, cookie, body)).await;
    assert_eq!(response.status(), expected, "{method} {path}");
    response
}

async fn body_bytes(response: Response) -> Vec<u8> {
    to_bytes(response.into_body(), 16 * 1024 * 1024)
        .await
        .unwrap()
        .to_vec()
}

async fn json_body(response: Response) -> serde_json::Value {
    serde_json::from_slice(&body_bytes(response).await).unwrap()
}

fn session_cookie(response: &Response) -> String {
    response.headers()[header::SET_COOKIE]
        .to_str()
        .unwrap()
        .split(';')
        .next()
        .unwrap()
        .to_owned()
}

async fn login(app: &Router, path: &str) -> String {
    let response = assert_status(
        app,
        Method::POST,
        path,
        None,
        Some(r#"{"username":"operator","password":"correct horse"}"#),
        StatusCode::OK,
    )
    .await;
    session_cookie(&response)
}

async fn create_feed(app: &Router, cookie: &str, display_name: &str) -> String {
    let body = format!(r#"{{"display_name":"{display_name}"}}"#);
    let response = assert_status(
        app,
        Method::POST,
        "/api/management/feeds",
        Some(cookie),
        Some(&body),
        StatusCode::CREATED,
    )
    .await;
    let feed = json_body(response).await;
    assert_eq!(feed["display_name"], display_name);
    assert_eq!(feed["active"], true);
    feed["id"].as_str().unwrap().to_owned()
}

#[tokio::test]
async fn every_management_route_requires_a_valid_session() {
    let (pool, path) = test_support::database().await;
    let app = test_app(&pool);

    let routes = [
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

    for (method, route) in &routes {
        for cookie in [None, Some("kpapers_session=forged")] {
            let response = send(
                &app,
                request(method.clone(), route, cookie, Some("{broken")),
            )
            .await;
            assert_eq!(
                response.status(),
                StatusCode::UNAUTHORIZED,
                "{method} {route}"
            );
            assert!(
                body_bytes(response).await.is_empty(),
                "{method} {route} returned a body"
            );
        }
    }

    test_support::cleanup(pool, path).await;
}

#[tokio::test]
async fn public_routes_keep_their_statuses_bodies_and_login_cookies() {
    let (pool, path) = test_support::database().await;
    sqlx::query("INSERT INTO feeds (id, slug, display_name, description) VALUES ('feed', 'feed', 'Feed Name', 'Feed description')")
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO feeds (id, slug, display_name, active) VALUES ('archived', 'archived', 'Archived', 0)")
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES ('feed', 2026)")
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('month', 'feed', 2026, 1, 'yandex_disk', 'https://disk.yandex.ru/d/feed')")
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, publication_date, extraction_status) VALUES ('doc', 'month', 'doc.pdf', '2026-01-01 Doc.pdf', 'https://fixture.invalid/doc.pdf', 'src', 10, '2026-01-01', 'success')")
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES ('doc', 'cached', 'Text', 'Text', '<h1>Doc</h1><p>Body</p>', 1)")
        .execute(&pool)
        .await
        .unwrap();
    let app = test_app(&pool);

    let health = assert_status(&app, Method::GET, "/healthz", None, None, StatusCode::OK).await;
    assert_eq!(json_body(health).await, serde_json::json!({"status": "ok"}));

    for login_path in ["/api/login", "/api/management/login"] {
        let response = send(
            &app,
            request(Method::POST, login_path, None, Some("{broken")),
        )
        .await;
        assert!(
            matches!(
                response.status(),
                StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
            ),
            "{login_path} produced {}",
            response.status()
        );
        assert_status(
            &app,
            Method::POST,
            login_path,
            None,
            Some(r#"{"username":"operator","password":"wrong"}"#),
            StatusCode::UNAUTHORIZED,
        )
        .await;
        let cookie = login(&app, login_path).await;
        assert!(cookie.starts_with("kpapers_session="), "{login_path}");
    }

    let response =
        assert_status(&app, Method::GET, "/feeds/feed", None, None, StatusCode::OK).await;
    assert_eq!(
        response.headers()[header::CONTENT_TYPE],
        "application/rss+xml; charset=utf-8"
    );
    let xml = String::from_utf8(body_bytes(response).await).unwrap();
    assert!(xml.starts_with("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<rss version=\"2.0\""));
    assert!(xml.contains("<title>Feed Name</title>"));
    assert!(xml.contains("<description>Feed description</description>"));
    assert!(xml.contains("<guid isPermaLink=\"false\">doc</guid>"));
    assert!(xml.ends_with("</channel></rss>"));

    for missing in ["/feeds/missing", "/feeds/archived"] {
        assert_status(
            &app,
            Method::GET,
            missing,
            None,
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }

    assert_status(
        &app,
        Method::GET,
        "/documents/missing/download",
        None,
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    test_support::cleanup(pool, path).await;
}

#[tokio::test]
async fn session_settings_and_proxy_routes_preserve_contracts() {
    let (pool, path) = test_support::database().await;
    let app = test_app(&pool);
    let cookie = login(&app, "/api/login").await;

    let session = assert_status(
        &app,
        Method::GET,
        "/api/management/session",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(session).await,
        serde_json::json!({"status": "authenticated"})
    );
    let logout = assert_status(
        &app,
        Method::DELETE,
        "/api/management/session",
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    assert_eq!(
        logout.headers()[header::SET_COOKIE],
        "kpapers_session=; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=0; Secure"
    );
    assert!(body_bytes(logout).await.is_empty());

    let settings = assert_status(
        &app,
        Method::GET,
        "/api/management/settings/forum-discovery",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(settings).await,
        serde_json::json!({"interval_seconds": 3600})
    );
    for invalid in [
        r#"{"interval_seconds":0}"#,
        r#"{"interval_seconds":59}"#,
        r#"{"interval_seconds":604801}"#,
        r#"{"interval_seconds":"soon"}"#,
    ] {
        let response = send(
            &app,
            request(
                Method::PUT,
                "/api/management/settings/forum-discovery",
                Some(&cookie),
                Some(invalid),
            ),
        )
        .await;
        assert!(
            matches!(
                response.status(),
                StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
            ),
            "{invalid} produced {}",
            response.status()
        );
    }
    let updated = assert_status(
        &app,
        Method::PUT,
        "/api/management/settings/forum-discovery",
        Some(&cookie),
        Some(r#"{"interval_seconds":120}"#),
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(updated).await,
        serde_json::json!({"interval_seconds": 120})
    );

    let global = assert_status(
        &app,
        Method::GET,
        "/api/management/settings/proxy",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(global).await,
        serde_json::json!({"configured": false, "endpoint": null})
    );
    assert_status(
        &app,
        Method::PUT,
        "/api/management/settings/proxy",
        Some(&cookie),
        Some(r#"{"proxy_url":"ftp://proxy.example:21"}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    let saved = assert_status(
        &app,
        Method::PUT,
        "/api/management/settings/proxy",
        Some(&cookie),
        Some(r#"{"proxy_url":"http://alice:topsecret@proxy.example:8080"}"#),
        StatusCode::OK,
    )
    .await;
    let saved = json_body(saved).await;
    assert_eq!(saved["configured"], true);
    assert_eq!(
        saved["endpoint"],
        "http://redacted:redacted@proxy.example:8080/"
    );
    assert!(!saved.to_string().contains("topsecret"));
    let global = assert_status(
        &app,
        Method::GET,
        "/api/management/settings/proxy",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(json_body(global).await, saved);
    assert_status(
        &app,
        Method::DELETE,
        "/api/management/settings/proxy",
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    let global = assert_status(
        &app,
        Method::GET,
        "/api/management/settings/proxy",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(global).await,
        serde_json::json!({"configured": false, "endpoint": null})
    );

    let feed_id = create_feed(&app, &cookie, "Proxy Feed").await;
    let feed_proxy = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/feeds/{feed_id}/proxy"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(feed_proxy).await,
        serde_json::json!({"mode": "inherit", "configured": false, "endpoint": null})
    );
    for invalid in [
        r#"{"mode":"custom","proxy_url":"http://proxy.example"}"#,
        r#"{"mode":"custom"}"#,
        r#"{"mode":"inherit","proxy_url":"http://proxy.example:8080"}"#,
        r#"{"mode":"direct","proxy_url":"http://proxy.example:8080"}"#,
        r#"{"mode":"other"}"#,
    ] {
        assert_status(
            &app,
            Method::PUT,
            &format!("/api/management/feeds/{feed_id}/proxy"),
            Some(&cookie),
            Some(invalid),
            StatusCode::BAD_REQUEST,
        )
        .await;
    }
    let custom = assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/proxy"),
        Some(&cookie),
        Some(r#"{"mode":"custom","proxy_url":"socks5://alice:topsecret@proxy.example:1080"}"#),
        StatusCode::OK,
    )
    .await;
    let custom = json_body(custom).await;
    assert_eq!(custom["mode"], "custom");
    assert_eq!(custom["configured"], true);
    assert!(
        custom["endpoint"]
            .as_str()
            .unwrap()
            .starts_with("socks5://")
    );
    assert!(!custom.to_string().contains("topsecret"));
    let direct = assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/proxy"),
        Some(&cookie),
        Some(r#"{"mode":"direct"}"#),
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(direct).await,
        serde_json::json!({"mode": "direct", "configured": false, "endpoint": null})
    );
    for method in [Method::GET, Method::PUT] {
        let body = (method == Method::PUT).then_some(r#"{"mode":"direct"}"#);
        assert_status(
            &app,
            method,
            "/api/management/feeds/missing/proxy",
            Some(&cookie),
            body,
            StatusCode::NOT_FOUND,
        )
        .await;
    }

    for (query, expected) in [
        ("", StatusCode::OK),
        ("?archived=true", StatusCode::OK),
        ("?archived=false", StatusCode::OK),
    ] {
        let response = assert_status(
            &app,
            Method::GET,
            &format!("/api/management/review-queue{query}"),
            Some(&cookie),
            None,
            expected,
        )
        .await;
        assert_eq!(json_body(response).await, serde_json::json!([]));
    }
    let response = send(
        &app,
        request(
            Method::GET,
            "/api/management/review-queue?archived=maybe",
            Some(&cookie),
            None,
        ),
    )
    .await;
    assert!(
        matches!(
            response.status(),
            StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
        ),
        "{}",
        response.status()
    );

    test_support::cleanup(pool, path).await;
}

#[tokio::test]
async fn feed_hierarchy_document_refresh_and_export_routes_preserve_contracts() {
    let (pool, path) = test_support::database().await;
    let app = test_app(&pool);
    let cookie = login(&app, "/api/login").await;

    for invalid in [
        r#"{"display_name":"   "}"#,
        r#"{"display_name":"Feed","refresh_interval_seconds":0}"#,
        r#"{"display_name":"Feed","refresh_interval_seconds":-5}"#,
        r#"{"display_name":"Feed","refresh_interval_seconds":"hourly"}"#,
    ] {
        let response = send(
            &app,
            request(
                Method::POST,
                "/api/management/feeds",
                Some(&cookie),
                Some(invalid),
            ),
        )
        .await;
        assert!(
            matches!(
                response.status(),
                StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
            ),
            "{invalid} produced {}",
            response.status()
        );
    }
    let feed_id = create_feed(&app, &cookie, "Route Test").await;
    let feeds = assert_status(
        &app,
        Method::GET,
        "/api/management/feeds",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    let feeds = json_body(feeds).await;
    assert_eq!(feeds.as_array().unwrap().len(), 1);
    assert_eq!(feeds[0]["id"], feed_id);
    assert_eq!(
        feeds[0]["refresh_interval_seconds"],
        serde_json::Value::Null
    );

    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}"),
        Some(&cookie),
        Some(r#"{"display_name":" "}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        "/api/management/feeds/missing",
        Some(&cookie),
        Some(r#"{"display_name":"Missing"}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    let updated = assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}"),
        Some(&cookie),
        Some(r#"{"display_name":"Route Test Renamed","description":"HTTP coverage","refresh_interval_seconds":3600}"#),
        StatusCode::OK,
    )
    .await;
    let updated = json_body(updated).await;
    assert_eq!(updated["display_name"], "Route Test Renamed");
    assert_eq!(updated["description"], "HTTP coverage");
    assert_eq!(updated["refresh_interval_seconds"], 3600);

    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/years"),
        Some(&cookie),
        Some(r#"{"year":10000}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::POST,
        "/api/management/feeds/missing/years",
        Some(&cookie),
        Some(r#"{"year":2026}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    let year = assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/years"),
        Some(&cookie),
        Some(r#"{"year":2026}"#),
        StatusCode::CREATED,
    )
    .await;
    assert_eq!(
        json_body(year).await,
        serde_json::json!({"feed_id": feed_id, "year": 2026, "active": true})
    );
    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/years"),
        Some(&cookie),
        Some(r#"{"year":2026}"#),
        StatusCode::CONFLICT,
    )
    .await;
    let years = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/feeds/{feed_id}/years"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(years).await,
        serde_json::json!([{"feed_id": feed_id, "year": 2026, "active": true}])
    );

    let response = send(
        &app,
        request(
            Method::GET,
            &format!("/api/management/feeds/{feed_id}/years/not-a-number/months"),
            Some(&cookie),
            None,
        ),
    )
    .await;
    assert!(matches!(
        response.status(),
        StatusCode::BAD_REQUEST | StatusCode::UNPROCESSABLE_ENTITY
    ));
    let months = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/feeds/{feed_id}/years/2026/months"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(json_body(months).await, serde_json::json!([]));

    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/years/2026/months/13"),
        Some(&cookie),
        Some(r#"{"source_url":"https://disk.yandex.ru/d/abc"}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/years/2026/months/1"),
        Some(&cookie),
        Some(r#"{"source_url":"http://disk.yandex.ru/d/abc"}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/years/2025/months/1"),
        Some(&cookie),
        Some(r#"{"source_url":"https://disk.yandex.ru/d/abc"}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    let month = assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/years/2026/months/1"),
        Some(&cookie),
        Some(r#"{"source_url":"https://disk.yandex.ru/d/abc"}"#),
        StatusCode::CREATED,
    )
    .await;
    let month = json_body(month).await;
    assert_eq!(month["feed_id"], feed_id);
    assert_eq!(month["year"], 2026);
    assert_eq!(month["month"], 1);
    assert_eq!(month["provider"], "yandex_disk");
    assert_eq!(month["active"], true);
    let month_id = month["id"].as_str().unwrap().to_owned();
    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/feeds/{feed_id}/years/2026/months/1"),
        Some(&cookie),
        Some(r#"{"source_url":"https://disk.yandex.ru/d/abc"}"#),
        StatusCode::CONFLICT,
    )
    .await;
    let months = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/feeds/{feed_id}/years/2026/months"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    let months = json_body(months).await;
    assert_eq!(months.as_array().unwrap().len(), 1);
    assert_eq!(months[0]["id"], month_id);

    let documents = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/months/{month_id}/documents"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(json_body(documents).await, serde_json::json!([]));

    sqlx::query("INSERT INTO source_documents (id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes, publication_date, extraction_status) VALUES ('doc-1', ?, 'doc-1.pdf', '2026-01-01 Doc.pdf', 'https://fixture.invalid/doc-1.pdf', 'src-1', 10, '2026-01-01', 'success')")
        .bind(&month_id)
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO cached_content (document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) VALUES ('doc-1', ?, 'Body for doc', 'Body for doc', '<h1>Doc</h1><p>Body for doc</p>', 1)")
        .bind(kpapers_api::pdf_processing::cache_fingerprint("src-1"))
        .execute(&pool)
        .await
        .unwrap();
    let documents = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/months/{month_id}/documents"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    let documents = json_body(documents).await;
    assert_eq!(documents.as_array().unwrap().len(), 1);
    assert_eq!(documents[0]["id"], "doc-1");
    assert_eq!(documents[0]["filename"], "2026-01-01 Doc.pdf");
    assert_eq!(documents[0]["extraction_status"], "success");
    assert_eq!(
        documents[0]["promotional_override"],
        serde_json::Value::Null
    );

    assert_status(
        &app,
        Method::PUT,
        "/api/management/documents/doc-1/promotion",
        Some(&cookie),
        Some(r#"{"override_value":"automatic"}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        "/api/management/documents/missing/promotion",
        Some(&cookie),
        Some(r#"{"override_value":null}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        "/api/management/documents/doc-1/promotion",
        Some(&cookie),
        Some(r#"{"override_value":"include"}"#),
        StatusCode::NO_CONTENT,
    )
    .await;
    let documents = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/months/{month_id}/documents"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(documents).await[0]["promotional_override"],
        "include"
    );
    assert_status(
        &app,
        Method::PUT,
        "/api/management/documents/doc-1/promotion",
        Some(&cookie),
        Some(r#"{"override_value":null}"#),
        StatusCode::NO_CONTENT,
    )
    .await;

    let extracted = assert_status(
        &app,
        Method::POST,
        "/api/management/documents/doc-1/extract",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(extracted).await,
        serde_json::json!({
            "status": "cached",
            "page_count": 1,
            "characters": 12,
            "first_page_sample": "Body for doc",
        })
    );
    assert_status(
        &app,
        Method::POST,
        "/api/management/documents/missing/extract",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::GET,
        "/api/management/documents/missing/source",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    let rss = assert_status(
        &app,
        Method::GET,
        &format!("/feeds/{feed_id}"),
        None,
        None,
        StatusCode::OK,
    )
    .await;
    let rss = String::from_utf8(body_bytes(rss).await).unwrap();
    assert!(rss.contains("<guid isPermaLink=\"false\">doc-1</guid>"));
    assert!(rss.contains("<title>Route Test Renamed</title>"));

    for (scope, path) in [
        ("feed", format!("/api/management/feeds/{feed_id}/refresh")),
        (
            "year",
            format!("/api/management/feeds/{feed_id}/years/2026/refresh"),
        ),
        (
            "month",
            format!("/api/management/months/{month_id}/refresh"),
        ),
    ] {
        let queued = assert_status(
            &app,
            Method::POST,
            &path,
            Some(&cookie),
            None,
            StatusCode::ACCEPTED,
        )
        .await;
        let queued = json_body(queued).await;
        assert_eq!(queued["status"], "queued", "{scope}");
        assert!(queued["job_id"].as_str().is_some_and(|id| !id.is_empty()));
    }
    for path in [
        "/api/management/feeds/missing/refresh".to_owned(),
        format!("/api/management/feeds/{feed_id}/years/1999/refresh"),
        "/api/management/months/missing/refresh".to_owned(),
    ] {
        assert_status(
            &app,
            Method::POST,
            &path,
            Some(&cookie),
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }

    for (path, expected_entries) in [
        (format!("/api/management/feeds/{feed_id}/export"), 1),
        (
            format!("/api/management/feeds/{feed_id}/years/2026/export"),
            1,
        ),
        (format!("/api/management/months/{month_id}/export"), 1),
    ] {
        let response = assert_status(
            &app,
            Method::GET,
            &path,
            Some(&cookie),
            None,
            StatusCode::OK,
        )
        .await;
        assert_eq!(response.headers()[header::CONTENT_TYPE], "application/zip");
        let disposition = response.headers()[header::CONTENT_DISPOSITION]
            .to_str()
            .unwrap()
            .to_owned();
        assert!(disposition.starts_with("attachment; filename=\""));
        assert!(disposition.ends_with(".zip\""));
        let bytes = body_bytes(response).await;
        let archive = zip::ZipArchive::new(Cursor::new(bytes)).unwrap();
        assert_eq!(archive.len(), expected_entries, "{path}");
    }
    for path in [
        "/api/management/feeds/missing/export".to_owned(),
        format!("/api/management/feeds/{feed_id}/years/1999/export"),
        "/api/management/months/missing/export".to_owned(),
    ] {
        assert_status(
            &app,
            Method::GET,
            &path,
            Some(&cookie),
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }

    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/months/{month_id}/archive"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    let rss = assert_status(
        &app,
        Method::GET,
        &format!("/feeds/{feed_id}"),
        None,
        None,
        StatusCode::OK,
    )
    .await;
    assert!(
        !String::from_utf8(body_bytes(rss).await)
            .unwrap()
            .contains("doc-1")
    );
    assert_status(
        &app,
        Method::GET,
        "/documents/doc-1/download",
        None,
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/months/{month_id}/restore"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    for path in [
        "/api/management/months/missing/archive".to_owned(),
        "/api/management/months/missing/restore".to_owned(),
        "/api/management/months/missing/discover".to_owned(),
    ] {
        assert_status(
            &app,
            Method::POST,
            &path,
            Some(&cookie),
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }
    sqlx::query("UPDATE feed_months SET source_url='https://example.invalid/' WHERE id=?")
        .bind(&month_id)
        .execute(&pool)
        .await
        .unwrap();
    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/months/{month_id}/discover"),
        Some(&cookie),
        None,
        StatusCode::BAD_GATEWAY,
    )
    .await;

    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/years/2026/archive"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    let rss = assert_status(
        &app,
        Method::GET,
        &format!("/feeds/{feed_id}"),
        None,
        None,
        StatusCode::OK,
    )
    .await;
    assert!(
        !String::from_utf8(body_bytes(rss).await)
            .unwrap()
            .contains("doc-1")
    );
    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/years/2026/restore"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    for path in [
        format!("/api/management/feeds/{feed_id}/years/1999/archive"),
        format!("/api/management/feeds/{feed_id}/years/1999/restore"),
    ] {
        assert_status(
            &app,
            Method::POST,
            &path,
            Some(&cookie),
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }

    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/archive"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    assert_status(
        &app,
        Method::GET,
        &format!("/feeds/{feed_id}"),
        None,
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::GET,
        &format!("/api/management/feeds/{feed_id}/export"),
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/restore"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    assert_status(
        &app,
        Method::POST,
        "/api/management/feeds/missing/archive",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    assert_status(
        &app,
        Method::DELETE,
        &format!("/api/management/feeds/{feed_id}"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    let feeds = assert_status(
        &app,
        Method::GET,
        "/api/management/feeds",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(json_body(feeds).await[0]["active"], false);
    assert_status(
        &app,
        Method::DELETE,
        &format!("/api/management/feeds/{feed_id}"),
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::POST,
        &format!("/api/management/feeds/{feed_id}/restore"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;

    for (method, path) in [
        (Method::DELETE, format!("/api/management/months/{month_id}")),
        (
            Method::DELETE,
            format!("/api/management/feeds/{feed_id}/years/2026"),
        ),
        (
            Method::DELETE,
            format!("/api/management/feeds/{feed_id}/permanent"),
        ),
    ] {
        assert_status(
            &app,
            method.clone(),
            &path,
            Some(&cookie),
            None,
            StatusCode::NO_CONTENT,
        )
        .await;
        assert_status(
            &app,
            method,
            &path,
            Some(&cookie),
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }
    for path in [
        "/api/management/months/missing",
        "/api/management/feeds/missing/years/2026",
        "/api/management/feeds/missing/permanent",
    ] {
        assert_status(
            &app,
            Method::DELETE,
            path,
            Some(&cookie),
            None,
            StatusCode::NOT_FOUND,
        )
        .await;
    }

    test_support::cleanup(pool, path).await;
}

#[tokio::test]
async fn forum_search_routes_preserve_contracts() {
    let (pool, path) = test_support::database().await;
    let app = test_app(&pool);
    let cookie = login(&app, "/api/login").await;
    let feed_id = create_feed(&app, &cookie, "Search Feed").await;
    let other_feed_id = create_feed(&app, &cookie, "Other Feed").await;
    sqlx::query("INSERT INTO feed_years (feed_id, year) VALUES (?, 2026)")
        .bind(&feed_id)
        .execute(&pool)
        .await
        .unwrap();
    sqlx::query("INSERT INTO feed_months (id, feed_id, year, month, provider, source_url) VALUES ('linked-month', ?, 2026, 1, 'yandex_disk', 'https://disk.yandex.ru/d/search')")
        .bind(&feed_id)
        .execute(&pool)
        .await
        .unwrap();

    let searches = assert_status(
        &app,
        Method::GET,
        "/api/management/searches",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(json_body(searches).await, serde_json::json!([]));

    for invalid in [
        r#"{"feed_id":"SEARCH_FEED","term":"   ","year":2026}"#,
        r#"{"feed_id":"SEARCH_FEED","term":"term","year":0}"#,
        r#"{"feed_id":"SEARCH_FEED","term":"term","year":10000}"#,
    ] {
        let body = invalid.replace("SEARCH_FEED", &feed_id);
        assert_status(
            &app,
            Method::POST,
            "/api/management/searches",
            Some(&cookie),
            Some(&body),
            StatusCode::BAD_REQUEST,
        )
        .await;
    }
    assert_status(
        &app,
        Method::POST,
        "/api/management/searches",
        Some(&cookie),
        Some(r#"{"feed_id":"missing","term":"term","year":2026}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    let create_body = format!(r#"{{"feed_id":"{feed_id}","term":"  coffee  ","year":2026}}"#);
    let search = assert_status(
        &app,
        Method::POST,
        "/api/management/searches",
        Some(&cookie),
        Some(&create_body),
        StatusCode::CREATED,
    )
    .await;
    let search = json_body(search).await;
    assert_eq!(search["feed_id"], feed_id);
    assert_eq!(search["feed_name"], "Search Feed");
    assert_eq!(search["term"], "coffee");
    assert_eq!(search["year"], 2026);
    assert_eq!(search["last_attempt_at"], serde_json::Value::Null);
    let search_id = search["id"].as_str().unwrap().to_owned();
    assert_status(
        &app,
        Method::POST,
        "/api/management/searches",
        Some(&cookie),
        Some(&create_body),
        StatusCode::CONFLICT,
    )
    .await;
    let other_body = format!(r#"{{"feed_id":"{other_feed_id}","term":"tea","year":2026}}"#);
    assert_status(
        &app,
        Method::POST,
        "/api/management/searches",
        Some(&cookie),
        Some(&other_body),
        StatusCode::CREATED,
    )
    .await;

    let searches = assert_status(
        &app,
        Method::GET,
        "/api/management/searches",
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(json_body(searches).await.as_array().unwrap().len(), 2);

    let results = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/searches/{search_id}/results"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    let results = json_body(results).await;
    assert_eq!(results["search"]["id"], search_id);
    let months = results["months"].as_array().unwrap();
    assert_eq!(months.len(), 12);
    assert_eq!(months[0]["month"], 1);
    assert_eq!(months[0]["source_linked"], true);
    assert_eq!(months[0]["manual_thread_url"], serde_json::Value::Null);
    assert_eq!(months[0]["threads"], serde_json::json!([]));
    assert_eq!(months[1]["source_linked"], false);
    assert_status(
        &app,
        Method::GET,
        "/api/management/searches/missing/results",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/searches/{search_id}"),
        Some(&cookie),
        Some(&format!(
            r#"{{"feed_id":"{feed_id}","term":" ","year":2026}}"#
        )),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        "/api/management/searches/missing",
        Some(&cookie),
        Some(&format!(
            r#"{{"feed_id":"{feed_id}","term":"x","year":2026}}"#
        )),
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/searches/{search_id}"),
        Some(&cookie),
        Some(r#"{"feed_id":"missing","term":"x","year":2026}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/searches/{search_id}"),
        Some(&cookie),
        Some(&other_body),
        StatusCode::CONFLICT,
    )
    .await;
    let updated = assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/searches/{search_id}"),
        Some(&cookie),
        Some(&format!(
            r#"{{"feed_id":"{feed_id}","term":" espresso ","year":2027}}"#
        )),
        StatusCode::OK,
    )
    .await;
    let updated = json_body(updated).await;
    assert_eq!(updated["term"], "espresso");
    assert_eq!(updated["year"], 2027);

    let manual_path = format!("/api/management/searches/{search_id}/months/1/manual-url");
    for invalid in [
        r#"{"url":"https://evil.example/threads/coffee.1/"}"#,
        r#"{"url":"http://skladchik.org/threads/coffee.1/"}"#,
        r#"{"url":"https://skladchik.org/threads/"}"#,
        r#"{"url":"https://user:pass@skladchik.org/threads/coffee.1/"}"#,
    ] {
        assert_status(
            &app,
            Method::PUT,
            &manual_path,
            Some(&cookie),
            Some(invalid),
            StatusCode::BAD_REQUEST,
        )
        .await;
    }
    assert_status(
        &app,
        Method::PUT,
        &format!("/api/management/searches/{search_id}/months/13/manual-url"),
        Some(&cookie),
        Some(r#"{"url":"https://skladchik.org/threads/coffee.1/"}"#),
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        "/api/management/searches/missing/months/1/manual-url",
        Some(&cookie),
        Some(r#"{"url":"https://skladchik.org/threads/coffee.1/"}"#),
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::PUT,
        &manual_path,
        Some(&cookie),
        Some(r#"{"url":"https://skladchik.org/threads/coffee.1/"}"#),
        StatusCode::NO_CONTENT,
    )
    .await;
    let results = assert_status(
        &app,
        Method::GET,
        &format!("/api/management/searches/{search_id}/results"),
        Some(&cookie),
        None,
        StatusCode::OK,
    )
    .await;
    assert_eq!(
        json_body(results).await["months"][0]["manual_thread_url"],
        "https://skladchik.org/threads/coffee.1/"
    );
    assert_status(
        &app,
        Method::DELETE,
        &format!("/api/management/searches/{search_id}/months/13/manual-url"),
        Some(&cookie),
        None,
        StatusCode::BAD_REQUEST,
    )
    .await;
    assert_status(
        &app,
        Method::DELETE,
        "/api/management/searches/missing/months/1/manual-url",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::DELETE,
        &manual_path,
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    assert_status(
        &app,
        Method::DELETE,
        &manual_path,
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    assert_status(
        &app,
        Method::POST,
        "/api/management/searches/missing/discover",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    assert_status(
        &app,
        Method::DELETE,
        "/api/management/searches/missing",
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;
    assert_status(
        &app,
        Method::DELETE,
        &format!("/api/management/searches/{search_id}"),
        Some(&cookie),
        None,
        StatusCode::NO_CONTENT,
    )
    .await;
    assert_status(
        &app,
        Method::DELETE,
        &format!("/api/management/searches/{search_id}"),
        Some(&cookie),
        None,
        StatusCode::NOT_FOUND,
    )
    .await;

    test_support::cleanup(pool, path).await;
}
