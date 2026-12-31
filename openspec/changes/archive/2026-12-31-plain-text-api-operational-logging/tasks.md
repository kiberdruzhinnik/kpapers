# Tasks

## 1. Replace the application JSON handler with plain-text logging

- [x] 1.1 Replace the custom JSON `slog` handler with the standard text handler in `internal/logging`, keeping `Init` and `InitWithWriter` behavior and existing error-summary protections; update `internal/logging/logging_test.go` to verify one-line plain-text event fields and credential redaction, and verify `go test ./internal/logging` passes.

## 2. Update API startup tests and deployment documentation

- [x] 2.1 Update startup-failure assertions in `cmd/kpapers-api/main_test.go` to verify a single plain-text error line on stdout and no duplicate stderr output; verify `go test ./cmd/kpapers-api` passes.
- [x] 2.2 Update `docs/deployment.md` to describe plain-text operational events alongside Gin's native HTTP access logs; verify the diagnostics wording no longer calls operational events structured and names the plain-text output.

## 3. Final verification

- [x] 3.1 Run `gofmt -l` on changed Go files (expect no output), `./scripts/check-go.sh`, and `openspec validate plain-text-api-operational-logging --strict`; verify all pass.
