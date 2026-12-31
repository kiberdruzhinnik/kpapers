# Design

## Context

`internal/httpapi/router.go` builds the API with `gin.New()`, sets explicit engine flags (`RedirectTrailingSlash = false`, `RedirectFixedPath = false`, `HandleMethodNotAllowed = true`, `NoRoute`, `NoMethod`), and attaches two custom middlewares via `engine.Use(api.requestLog(), api.recoverPanic())`:

- `requestLog()` writes a JSON `slog` event (`event=http_request`) after `c.Next()`.
- `recoverPanic()` wraps `gin.CustomRecovery` to log `event=http_request_panicked` via `slog` and return `{"error":"internal server error"}` with HTTP 500.

`internal/logging/logging.go` also contains an older `net/http` `RequestLog` wrapper and `statusWriter` type that production code no longer calls. Separately, `internal/logging` (`InitWithWriter`, `JSONHandler`, `Started`, `InitializationFailed`, `ServiceFailed`, `RefreshFailed`, `SafeErrorSummary`) still backs all non-HTTP operational events in `cmd/kpapers-api/main.go` and services.

`Dockerfile.api` sets no `GIN_MODE`, so Gin falls back to `debug` in the shipped container, emitting `[GIN-debug]` warnings and route lines via `debugPrint`. `internal/httpapi/router_test.go` calls `gin.SetMode(gin.TestMode)` once for package tests. Gin v1.13.0 is in use.

## Goals / Non-Goals

**Goals:**
- Ship the API image with Gin in release mode by default, with no `[GIN-debug]` startup banner or route dump.
- Use only Gin's built-in HTTP request logger and panic recovery (`gin.Default()`), with no custom HTTP tracking middleware.
- Remove the dead `net/http` request-logging helper and its test.
- Keep JSON operational logging for startup, initialization failure, service, and refresh events unchanged.

**Non-Goals:**
- Customizing Gin's log format, writer, skip paths, or query-string behavior (no `gin.LoggerWithConfig` or `gin.CustomRecovery`).
- Changing compose files (`compose.yaml`, `compose.e2e.yaml`, `deploy/truenas/compose.yaml`) — they build or pull `Dockerfile.api` and inherit its `ENV`.
- Replacing the structured JSON `slog` handler used for non-HTTP operational events.

## Decisions

### D1. Set `ENV GIN_MODE=release` in `Dockerfile.api`

Gin initializes its mode from `GIN_MODE` at package load time, so setting `ENV GIN_MODE=release` in the runtime stage of `Dockerfile.api` makes `gin.Default()` and `debugPrint` run in release mode in the container.

- Alternative: call `gin.SetMode(gin.ReleaseMode)` inside `NewRouter` or `serve()`. Rejected for `NewRouter` because `NewRouter` runs after package init and per test in `internal/httpapi`, where unconditionally forcing release mode would override `gin.TestMode` (and produce `[GIN-debug]` noise or unexpected test output). Relying on package-init env handling in the image is cleaner and keeps `NewRouter` mode-agnostic.
- Operators can still override `GIN_MODE` explicitly through container environment configuration; default deployments need no compose edits.
- Add `ENV GIN_MODE=release` next to the existing `ENV DATABASE_URL=...` lines in `Dockerfile.api`.

### D2. Replace `gin.New()` and custom middleware with `gin.Default()`

In `NewRouter`, construct `engine := gin.Default()` and delete `engine.Use(api.requestLog(), api.recoverPanic())` along with the `requestLog()` and `recoverPanic()` methods on `server`. Delete the now-unused `"log/slog"` import from `router.go` (`fmt` and `time` remain in use elsewhere in the file). Leave engine flags, `NoRoute`/`NoMethod` handlers, auth groups, and all routes untouched.

What default Gin gives us in release mode:
- `gin.Logger()` writes `[GIN] <timestamp> | <status> | <latency> | <client-ip> | <method> <path>` lines to `gin.DefaultWriter` (`os.Stdout`). When `RawQuery` is non-empty, Gin appends `?` + `RawQuery` to `Path` because `LoggerConfig.SkipQueryString` defaults to `false`. Cookies and `Authorization` headers are not logged.
- `gin.Recovery()` recovers handler panics, logs a `[Recovery] ...` message with stack trace to `gin.DefaultErrorWriter` (`os.Stderr`), and aborts with HTTP 500 with an empty body (`defaultHandleRecovery` calls `c.AbortWithStatus(http.StatusInternalServerError)`). In release mode (`IsDebugging() == false`) it does not dump request headers or query strings on panic.

- Alternatives considered:
  - `gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true})`: keeps query strings out of access logs, but is no longer strictly `gin.Default()`; user asked to leave only default Gin tracking.
  - Keep `gin.New()` + `gin.Logger(), gin.Recovery()` explicitly: equivalent middleware behavior to `gin.Default()` but less idiomatic; `gin.Default()` directly expresses "default Gin".

### D3. Remove dead `RequestLog` and `statusWriter` from `internal/logging`

Delete `RequestLog` and `statusWriter` from `internal/logging/logging.go`, the `TestRequestLogRecordsPathWithoutQuerySecrets` test (and its helper if only used there) from `internal/logging/logging_test.go`, and the now-unused `net/http` import from `logging.go` (`time` is still used by `JSONHandler.Handle`, `net` by `Started`). Keep `JSONHandler` and `InitWithWriter` so `main.go` startup/error/service/refresh events stay structured JSON on stdout.

### D4. Align tests and docs

- In `internal/httpapi`, add or update a focused test that registers a panic route on the router (or verifies middleware behavior) and asserts a recovered panic yields HTTP 500 without requiring the old JSON body, and verify router construction still works with the engine flags and routes unchanged. Existing `router_test.go` keeps `gin.SetMode(gin.TestMode)`; Gin's default logger writing `[GIN]` lines to stdout during tests is expected and harmless.
- Update `docs/deployment.md` line 61 so container diagnostics reference operational logs plus Gin's default HTTP access logs rather than uniformly structured logs.

## Risks / Trade-offs

- **Risk: Query strings appear in access logs** — Gin's default logger appends `RawQuery`, so a client placing secrets in a URL query parameter would have them written to stdout logs. → Mitigation: login and management credentials are sent in JSON bodies and session cookies (not query params); the `api-logging` delta scopes the credential-omission scenario to headers and cookies; record the `SkipQueryString` option in case strict query redaction is later desired.
- **Risk: Panic response contract changes** — unhandled panics now return an empty HTTP 500 body instead of `{"error":"internal server error"}`. → Mitigation: documented as breaking in `proposal.md`; standard API clients treat non-2xx responses by status.
- **Risk: Mixed stdout format and stderr panic logs** — stdout now mixes JSON operational events with plain-text `[GIN]` access lines, and default recovery logs go to stderr (`DefaultErrorWriter`). → Mitigation: documented in spec delta and `docs/deployment.md`; log collectors collect container stdout/stderr streams.
- **Risk: `NoRoute`/`NoMethod` behavior changes subtly** — `gin.Default()` is `gin.New()` plus `Logger()` and `Recovery()`, so engine flags and `NoRoute`/`NoMethod` handlers behave identically. → Mitigation: run existing `internal/httpapi` router contract tests to confirm.
