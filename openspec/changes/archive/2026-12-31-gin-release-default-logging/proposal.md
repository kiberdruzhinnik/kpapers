# Proposal

## Why

The deployed API container starts Gin in its default `debug` mode, flooding stdout with `[GIN-debug]` warnings and route-registration lines, while HTTP request and panic tracking are handled by custom middleware that duplicates what Gin already provides. Operators want a quiet release-mode container that uses only Gin's built-in request logging and recovery tracking, with no custom HTTP tracking layers.

## What Changes

- Run the API container with Gin release mode (`ENV GIN_MODE=release` in `Dockerfile.api`) so the binary starts without debug-mode warnings or route dumps.
- Replace `gin.New()` plus the custom `requestLog()` and `recoverPanic()` middleware in `internal/httpapi/router.go` with `gin.Default()`, keeping Gin's default `gin.Logger()` and `gin.Recovery()` middleware.
- Remove the unused `RequestLog` middleware and `statusWriter` from `internal/logging/logging.go` along with their unit test.
- Update `docs/deployment.md` wording that promises structured container logs for HTTP traffic.
- **BREAKING** (log format and consumers): HTTP request completion lines change from JSON `{"fields":{"event":"http_request",...}}` events to Gin's default plain-text `[GIN] ...` lines. Startup, init-failure, service, and refresh events remain structured JSON.
- **BREAKING** (observable behavior): Gin's default logger includes the raw query string (`URL.Path` plus `RawQuery`) when present, and Gin's default recovery returns an empty HTTP 500 body instead of `{"error":"internal server error"}`, logging panics through Gin's default recovery logger.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `api-logging`: Change the HTTP request event requirement from a structured JSON event with path-only redaction to Gin's default request log line on stdout, and add a requirement that the shipped API container runs Gin in release mode without debug route output.

## Impact

- Code: `internal/httpapi/router.go`, `internal/logging/logging.go`, `internal/logging/logging_test.go`.
- Container/build: `Dockerfile.api` (all Compose deployments inherit this image, so no Compose file changes are required).
- Docs: `docs/deployment.md` (diagnostics wording).
- Tests: update `internal/httpapi` tests if any assert custom panic JSON or middleware log capture; verify `router_test.go` `gin.TestMode` behavior is unaffected by container-level `GIN_MODE`.
- Spec: delta against `api-logging` only; `container-deployment` requirements are unchanged.
