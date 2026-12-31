# api-logging Specification

## Purpose

Provides operators with API operational events through the container's standard output stream, where the container platform can collect and display them.

## Requirements

### Requirement: API operational events are written to stdout
The API SHALL emit startup, HTTP request, and background refresh processing events to stdout so container log collection can expose them.

#### Scenario: API starts successfully
- **WHEN** the API completes initialization and begins serving requests
- **THEN** it writes a startup event to stdout

#### Scenario: API initialization fails
- **WHEN** API initialization fails
- **THEN** it writes a structured error event to stdout, exits with a nonzero status, and does not duplicate the error as plain text on stderr

#### Scenario: API utility command fails
- **WHEN** the `--healthcheck` or `--hash-password` command fails
- **THEN** it exits with a nonzero status and emits a useful diagnostic

#### Scenario: API handles an HTTP request
- **WHEN** the API finishes handling an HTTP request
- **THEN** it writes the HTTP router's default access log line to stdout with the method, request path, response status, and request duration

#### Scenario: Background refresh work fails
- **WHEN** the scheduler fails to enqueue due work or process a refresh job
- **THEN** it writes an error event to stdout with enough context to identify the failed operation

### Requirement: API logs do not expose sensitive values
The API SHALL NOT include passwords, session credentials, cookies, signing keys, or provider access credentials in its log output.

#### Scenario: Request contains credentials
- **WHEN** a request includes authentication credentials or session cookies
- **THEN** the corresponding HTTP access log line omits those values

#### Scenario: Provider operation fails
- **WHEN** a provider operation fails with a response or URL containing sensitive data
- **THEN** the error event omits credentials and secret-bearing URL components

### Requirement: API container runs without HTTP router debug output
The shipped API container image SHALL run the HTTP router in release mode so startup output contains operational logs rather than debug-mode warnings or route registration output.

#### Scenario: Container starts with default configuration
- **WHEN** the API container starts with its default environment configuration
- **THEN** the HTTP router runs in release mode and no debug-mode warnings or route registration lines are written to process output
