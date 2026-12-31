# Tasks

## 1. Switch HTTP router to default Gin tracking

- [x] 1.1 In `internal/httpapi/router.go`, replace `gin.New()` with `gin.Default()`, delete `engine.Use(api.requestLog(), api.recoverPanic())`, delete the `requestLog()` and `recoverPanic()` methods, remove the now-unused `"log/slog"` import, and update the `NewRouter` doc comment so it no longer claims Gin's default logger is unused. Keep engine flags (`RedirectTrailingSlash`, `RedirectFixedPath`, `HandleMethodNotAllowed`), `NoRoute`/`NoMethod`, and routes unchanged. Verify existing `go test ./internal/httpapi` contract tests pass.
- [x] 1.2 Add or update tests in `internal/httpapi` covering default Gin middleware behavior: a panicking route recovers to HTTP 500 without requiring the old `{"error":"internal server error"}` JSON body, and default access logs omit `Cookie` and `Authorization` header values (redirect `gin.DefaultWriter`/`gin.DefaultErrorWriter` to buffers in the test and restore them afterwards). Verify `go test ./internal/httpapi` passes.

## 2. Remove custom and dead HTTP request log helpers

- [x] 2.1 Delete `RequestLog` and `statusWriter` from `internal/logging/logging.go` (and unused `net/http` import) and delete `TestRequestLogRecordsPathWithoutQuerySecrets` from `internal/logging/logging_test.go` along with its now-unused `net/http` and `net/http/httptest` imports; keep `CaptureLogs` and `JSONHandler` helpers used by other tests. Verify `go test ./internal/logging` passes.

## 3. Configure container release mode and docs

- [x] 3.1 Add `ENV GIN_MODE=release` alongside the existing `ENV` directives in the runtime stage of `Dockerfile.api`. Verify with a release-mode startup check (e.g. build/run the binary or test with `GIN_MODE=release`) that router startup emits no `[GIN-debug]` warning or route registration lines and requests produce Gin's default `[GIN]` access log lines without JSON `event: "http_request"` events.
- [x] 3.2 Update `docs/deployment.md` (line 61 diagnostics wording) to describe operational logs plus Gin's default HTTP access logs instead of uniformly structured container logs, noting that access logs are plain text on stdout. Verify `grep -n "structured container logs" docs/deployment.md` returns no matches.

## 4. Final verification

- [x] 4.1 Run `gofmt -l` on changed Go files (expect no output), `go vet ./...`, and `go test ./...` (plus `./scripts/check-go.sh` where supported), and `openspec validate gin-release-default-logging --strict`; verify all pass.
