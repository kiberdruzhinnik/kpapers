# Design

## Context

`cmd/kpapers-api` installs the process-wide `slog` handler before starting the API. Startup, service, scheduler, discovery, and native PDF code all write through that handler, so one handler change covers those events. The handler is currently a custom JSON envelope. Gin's default request and recovery middleware write independently to their configured writers. API utility-command diagnostics already use plain text and do not pass through `slog`.

## Goals / Non-Goals

**Goals:**
- Emit every app-owned `slog` event as one physical line of readable text with time, level, message, event name, and contextual fields.
- Preserve event names, severity, context, output stream, and current error-summary protections.
- Keep Gin's default HTTP access and panic recovery output unchanged.

**Non-Goals:**
- Make operational events use Gin's request-specific status, latency, client, and method columns.
- Change event triggers, severity, business behavior, or existing API utility-command diagnostics.
- Add a logging dependency or introduce a second application logging API.

## Decisions

### D1. Use the standard `slog.TextHandler` as the process default

`Init` and `InitWithWriter` will install `slog.NewTextHandler` instead of the custom `JSONHandler`. The standard handler writes timestamp, level, message, and attributes as key-value text on a single line, and it safely handles concurrent log calls. This provides a compact format close to Gin's human-readable output without maintaining another formatter.

Alternatives considered:
- Keep the JSON handler: it preserves current JSON consumers but does not meet the plain-text output requirement.
- Add a custom formatter that reproduces Gin's exact columns: those columns describe HTTP requests and do not map naturally to startup or processing events; a second formatter would add maintenance without improving those events.

### D2. Preserve application event calls and fields

Keep the existing `slog` messages, event identifiers, levels, and context at startup, initialization failure, refresh scheduling, forum discovery, service extraction, and native PDF processing call sites. Keep `SafeErrorSummary` and upstream redaction in place. The handler changes serialization; event meaning and coverage stay the same.

### D3. Leave Gin middleware and utility diagnostics alone

`gin.Default()` continues to provide Gin's `[GIN]` access lines and `[Recovery]` panic output. API utility commands that write plain-text diagnostics directly to stderr remain unchanged. The process-wide `slog` handler only affects app-owned `slog` calls.

### D4. Verify text output at handler and process boundaries

Update logging tests to assert one-line text with the expected event and context fields, including credential-redaction cases. Update API startup-failure tests to assert a single plain-text error line on stdout and no duplicate stderr output. Keep Gin access and recovery tests unchanged, and update deployment docs to distinguish these text logs from Gin's native lines.

## Risks / Trade-offs

- **Log consumers may parse the existing JSON envelope** → Treat the format change as breaking and document the new `time=`, `level=`, `msg=`, and event/context fields.
- **Text lines may contain values with spaces or control characters** → Rely on `slog.TextHandler` quoting and escaping so each record remains one physical line.
- **A formatting change could weaken credential redaction accidentally** → Keep existing redaction helpers and tests, and assert that sensitive provider values do not appear in text output.

## Migration Plan

Deploy the new API image and update consumers that parse nested JSON events to read plain-text key-value lines. Rollback restores the prior image and JSON event format.
