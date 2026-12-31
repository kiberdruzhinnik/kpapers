package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kiberdruzhinnik/kpapers/internal/auth"
	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

func testRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database := testdb.New(t)
	runtime := config.FromLookup(func(name string) (string, bool) { return "", false })
	runtime.PublicBaseURL = "https://kpapers.example"
	runtime.E2EFixtureMode = true
	return testRouterWithRuntime(t, database, runtime)
}

func testRouterWithRuntime(t *testing.T, database *sql.DB, runtime config.AppConfig) *gin.Engine {
	t.Helper()
	passwordHash := "$argon2id$v=19$m=19456,t=2,p=1$AQEBAQEBAQEBAQEBAQEBAQ$gU6q4SSknyIca4APZ1i3UtP0/uH+4cvfdSY+F5MDR/Q"
	authentication, err := auth.FromConfig(config.FromLookup(func(name string) (string, bool) {
		switch name {
		case "OPERATOR_USERNAME":
			return "operator", true
		case "OPERATOR_PASSWORD_HASH":
			return passwordHash, true
		case "SESSION_SIGNING_KEY":
			return strings.Repeat("t", 32), true
		case "COOKIE_SECURE":
			return "false", true
		default:
			return "", false
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	return NewRouter(database, runtime, authentication, nil)
}

func TestPublicDownloadRedirectIsEmpty307(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "demo")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "article.pdf"), []byte("%PDF-fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("E2E_FIXTURE_MODE", "true")
	t.Setenv("E2E_FIXTURE_DIR", root)

	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 12)
	if _, err := database.ExecContext(context.Background(), "UPDATE feed_months SET source_url=? WHERE id=?", "fixture://demo/", "month"); err != nil {
		t.Fatal(err)
	}
	testdb.Document(t, database, "doc", "month", "article.pdf", "article.pdf", "publish", "success", nil)
	testdb.Cache(t, database, "doc", "source text", "<p>source text</p>")

	runtime := config.FromLookup(func(name string) (string, bool) { return "", false })
	runtime.E2EFixtureMode = true
	runtime.E2EFixtureDir = &root
	response := request(testRouterWithRuntime(t, database, runtime), http.MethodGet, "/documents/doc/download", "", nil)
	if response.Code != http.StatusTemporaryRedirect {
		t.Fatalf("download status = %d, want 307", response.Code)
	}
	if got, want := response.Header().Get("Location"), "https://fixture.invalid/demo/article.pdf"; got != want {
		t.Fatalf("download Location = %q, want %q", got, want)
	}
	if response.Body.Len() != 0 {
		t.Fatalf("download redirect body = %q, want empty", response.Body.String())
	}
}

func request(router http.Handler, method, target, cookie string, body []byte) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestRouterMatchesPublicAndAuthRejectionContract(t *testing.T) {
	router := testRouter(t)
	validCookie := "kpapers_session=NDEwMjQ0NDgwMDpZbUZ6Wld4cGJtVcsrAoqs63xlk9QFl1A1_NyNYNOgKBxhwVImq6iIi1YR"

	health := request(router, http.MethodGet, "/healthz?password=query-secret", "", nil)
	if health.Code != http.StatusOK || health.Header().Get("Content-Type") != "application/json" || health.Body.String() != `{"status":"ok"}` {
		t.Fatalf("health response = %d %q %q", health.Code, health.Header().Get("Content-Type"), health.Body.String())
	}
	management := request(router, http.MethodGet, "/api/management/session", validCookie, nil)
	if management.Code != http.StatusOK || management.Body.String() != `{"status":"authenticated"}` {
		t.Fatalf("authenticated session response = %d %q", management.Code, management.Body.String())
	}
	missingCookie := request(router, http.MethodGet, "/api/management/session", "", nil)
	if missingCookie.Code != http.StatusUnauthorized || missingCookie.Body.Len() != 0 {
		t.Fatalf("missing cookie response = %d %q", missingCookie.Code, missingCookie.Body.String())
	}
	invalidJSON := request(router, http.MethodPost, "/api/login?password=query-secret", "", []byte("{broken"))
	if invalidJSON.Code != http.StatusBadRequest || invalidJSON.Header().Get("Content-Type") != "text/plain; charset=utf-8" || invalidJSON.Body.String() != "Failed to parse the request body as JSON: key must be a string at line 1 column 2" {
		t.Fatalf("invalid JSON response = %d %q %q", invalidJSON.Code, invalidJSON.Header().Get("Content-Type"), invalidJSON.Body.String())
	}
	wrongMethod := request(router, http.MethodPost, "/healthz", "", nil)
	if wrongMethod.Code != http.StatusMethodNotAllowed || wrongMethod.Header().Get("Allow") != "GET,HEAD" || wrongMethod.Body.Len() != 0 {
		t.Fatalf("wrong method response = %d allow=%q body=%q", wrongMethod.Code, wrongMethod.Header().Get("Allow"), wrongMethod.Body.String())
	}
	for _, target := range []string{"/healthz/", "/not-a-route?password=query-secret"} {
		response := request(router, http.MethodGet, target, "", nil)
		if response.Code != http.StatusNotFound || response.Body.Len() != 0 {
			t.Errorf("unmatched route %q response = %d %q", target, response.Code, response.Body.String())
		}
	}
	oversized := request(router, http.MethodPost, "/api/login", "", bytes.Repeat([]byte(" "), maxJSONBodyBytes+1))
	if oversized.Code != http.StatusRequestEntityTooLarge || oversized.Body.String() != "Failed to buffer the request body: length limit exceeded" {
		t.Fatalf("oversized JSON response = %d %q", oversized.Code, oversized.Body.String())
	}
}

func TestRouterStrictQueryAndPathParsingUsesAxumRejectionText(t *testing.T) {
	router := testRouter(t)
	validCookie := "kpapers_session=NDEwMjQ0NDgwMDpZbUZ6Wld4cGJtVcsrAoqs63xlk9QFl1A1_NyNYNOgKBxhwVImq6iIi1YR"
	query := request(router, http.MethodPost, "/api/management/documents/doc/extract?force=maybe", validCookie, nil)
	if query.Code != http.StatusBadRequest || query.Body.String() != "Failed to deserialize query string: force: provided string was not `true` or `false`" {
		t.Fatalf("invalid bool query response = %d %q", query.Code, query.Body.String())
	}
	path := request(router, http.MethodGet, "/api/management/feeds/feed/years/not-a-number/months", validCookie, nil)
	want := "Invalid URL: Cannot parse value at index 1 with value `not-a-number` to a `i64`"
	if path.Code != http.StatusBadRequest || path.Body.String() != want {
		t.Fatalf("invalid int path response = %d %q", path.Code, path.Body.String())
	}
}

func TestRouterRegistersUnifiedFeedWildcardsAndAllAPISections(t *testing.T) {
	router := testRouter(t)
	required := map[string]bool{
		"GET /feeds/:feed_id": false,
		"GET /api/management/feeds/:feed_id/years/:year/months":        false,
		"PUT /api/management/feeds/:feed_id/years/:year/months/:month": false,
		"GET /api/management/documents/:document_id/source":            false,
		"POST /api/management/searches/:id/discover":                   false,
	}
	for _, route := range router.Routes() {
		key := route.Method + " " + route.Path
		if _, ok := required[key]; ok {
			required[key] = true
		}
	}
	for route, found := range required {
		if !found {
			t.Errorf("router did not register %s", route)
		}
	}
}

func TestRouterLoginAndLogoutCookieHeaders(t *testing.T) {
	router := testRouter(t)
	login := request(router, http.MethodPost, "/api/login", "", []byte(`{"username":"operator","password":"correct horse"}`))
	if login.Code != http.StatusOK || login.Body.String() != `{"authenticated":true}` {
		t.Fatalf("login response = %d %q", login.Code, login.Body.String())
	}
	if cookie := login.Header().Get("Set-Cookie"); !strings.HasPrefix(cookie, "kpapers_session=") || !strings.Contains(cookie, "; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=43200") {
		t.Fatalf("login cookie = %q", cookie)
	}
	logout := request(router, http.MethodDelete, "/api/management/session", "", nil)
	if logout.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated logout status = %d", logout.Code)
	}
	validCookie := "kpapers_session=NDEwMjQ0NDgwMDpZbUZ6Wld4cGJtVcsrAoqs63xlk9QFl1A1_NyNYNOgKBxhwVImq6iIi1YR"
	logout = request(router, http.MethodDelete, "/api/management/session", validCookie, nil)
	if logout.Code != http.StatusNoContent || logout.Header().Get("Set-Cookie") != auth.LogoutCookie() {
		t.Fatalf("logout response = %d cookie=%q", logout.Code, logout.Header().Get("Set-Cookie"))
	}
}

func captureGinWriters(t *testing.T) (*bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	previousWriter := gin.DefaultWriter
	previousErrorWriter := gin.DefaultErrorWriter
	accessLogs := &bytes.Buffer{}
	recoveryLogs := &bytes.Buffer{}
	gin.DefaultWriter = accessLogs
	gin.DefaultErrorWriter = recoveryLogs
	t.Cleanup(func() {
		gin.DefaultWriter = previousWriter
		gin.DefaultErrorWriter = previousErrorWriter
	})
	return accessLogs, recoveryLogs
}

func TestDefaultGinRecoveryReturnsInternalServerError(t *testing.T) {
	_, recoveryLogs := captureGinWriters(t)
	router := testRouter(t)
	router.GET("/test/panic", func(*gin.Context) {
		panic("test panic")
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/test/panic", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic response status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("panic response body = %q, want empty body", recorder.Body.String())
	}
	if !strings.Contains(recoveryLogs.String(), "[Recovery]") {
		t.Fatalf("recovery log = %q, want Gin recovery output", recoveryLogs.String())
	}
}

func TestDefaultGinAccessLogOmitsCredentialHeaders(t *testing.T) {
	accessLogs, _ := captureGinWriters(t)
	router := testRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Cookie", "kpapers_session=cookie-secret")
	req.Header.Set("Authorization", "Bearer authorization-secret")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("health response status = %d, want %d", recorder.Code, http.StatusOK)
	}

	logs := accessLogs.String()
	if !strings.Contains(logs, "[GIN]") {
		t.Fatalf("access log = %q, want Gin's default access log", logs)
	}
	for _, secret := range []string{"cookie-secret", "authorization-secret"} {
		if strings.Contains(logs, secret) {
			t.Errorf("access log exposed %q: %s", secret, logs)
		}
	}
}

func TestReleaseModeRouterUsesDefaultGinAccessLogs(t *testing.T) {
	previousMode := gin.Mode()
	gin.SetMode(gin.ReleaseMode)
	t.Cleanup(func() {
		gin.SetMode(previousMode)
	})
	accessLogs, _ := captureGinWriters(t)
	runtime := config.FromLookup(func(name string) (string, bool) { return "", false })
	router := testRouterWithRuntime(t, testdb.New(t), runtime)

	if strings.Contains(accessLogs.String(), "[GIN-debug]") {
		t.Fatalf("release-mode router startup emitted debug output: %s", accessLogs.String())
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("health response status = %d, want %d", recorder.Code, http.StatusOK)
	}
	logs := accessLogs.String()
	if !strings.Contains(logs, "[GIN]") {
		t.Fatalf("access log = %q, want Gin's default access log", logs)
	}
	if strings.Contains(logs, `"event":"http_request"`) || strings.Contains(logs, `"event": "http_request"`) {
		t.Fatalf("access log contains the removed JSON request event: %s", logs)
	}
}
