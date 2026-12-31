# Proposal

## Why

The API now uses Gin's default plain-text access and recovery logs, while its startup, scheduler, service, discovery, and PDF-processing events still use a nested JSON envelope. A consistent, readable format across API output will make container logs easier to scan while retaining the operational details those events provide.

## What Changes

- **BREAKING**: Replace nested JSON app-event envelopes with concise, one-line plain-text logs in a consistent style similar to Gin's default output; JSON-log consumers will need to adapt.
- Preserve event identifiers, the current startup, failure, scheduler, discovery, and PDF-processing coverage, contextual fields, and sensitive-value protections.
- Keep Gin's default HTTP access and panic recovery logs unchanged.
- Update the logging specification, tests, and deployment documentation to describe the unified output.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `api-logging`: Define plain-text output for app-owned operational events while retaining event coverage, stdout availability, and credential protections.

## Impact

- Logging implementation and API startup in `internal/logging` and `cmd/kpapers-api`.
- Operational event emitters in `internal/services` and `internal/pdf`.
- `api-logging` specification, related tests, and deployment log documentation.
