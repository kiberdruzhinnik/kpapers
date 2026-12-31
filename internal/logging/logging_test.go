package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
)

var captureMu sync.Mutex

func CaptureLogs(run func()) string {
	captureMu.Lock()
	defer captureMu.Unlock()
	previous := slog.Default()
	var output bytes.Buffer
	InitWithWriter(&output)
	defer slog.SetDefault(previous)
	run()
	return output.String()
}

func textLines(t *testing.T, logs string) []string {
	t.Helper()
	trimmed := strings.TrimSpace(logs)
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func TestStartupAndInitializationFailureEventsArePlainText(t *testing.T) {
	logs := CaptureLogs(func() {
		Started(&net.TCPAddr{IP: net.IPv4zero, Port: 8080})
		InitializationFailed(errors.New("database unavailable"))
	})
	lines := textLines(t, logs)
	if len(lines) != 2 {
		t.Fatalf("log line count = %d, want 2: %q", len(lines), logs)
	}
	for _, want := range []string{"level=INFO", `msg="API started"`, "event=api_started", "address=0.0.0.0:8080"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("startup line %q does not contain %q", lines[0], want)
		}
	}
	for _, want := range []string{"level=ERROR", `msg="API initialization failed"`, "event=api_initialization_failed", `error="database unavailable"`} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("failure line %q does not contain %q", lines[1], want)
		}
	}
}

func TestProviderFailureEventsOmitCredentialsAndSecretURLs(t *testing.T) {
	logs := CaptureLogs(func() {
		RefreshFailed("job-1", "month", "feed-1", "month-1", "provider token=plain-secret rejected https://user:pass@example.com/file.pdf?token=url-secret Authorization: Bearer header-secret password: spaced-secret")
	})
	lines := textLines(t, logs)
	if len(lines) != 1 {
		t.Fatalf("log line count = %d, want 1: %q", len(lines), logs)
	}
	if !strings.Contains(lines[0], "event=refresh_month_failed") {
		t.Fatalf("refresh event line = %q", lines[0])
	}
	if !strings.Contains(lines[0], `error="provider rejected"`) {
		t.Fatalf("error summary line = %q", lines[0])
	}
	for _, secret := range []string{"plain-secret", "url-secret", "user:pass", "example.com", "https://", "Authorization", "Bearer", "header-secret", "spaced-secret"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log leaked %q: %s", secret, logs)
		}
	}
}

func TestServiceFailuresEmitSafePlainTextDetails(t *testing.T) {
	logs := CaptureLogs(func() {
		ServiceFailed("extract_document", "request failed https://files.example/a?token=signed-value http://user:proxy-password@proxy.example")
	})
	lines := textLines(t, logs)
	if len(lines) != 1 {
		t.Fatalf("log line count = %d, want 1: %q", len(lines), logs)
	}
	for _, want := range []string{"event=service_operation_failed", "operation=extract_document", `error="request failed"`} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("service line %q does not contain %q", lines[0], want)
		}
	}
	if strings.Contains(logs, "signed-value") || strings.Contains(logs, "proxy-password") {
		t.Fatalf("service event leaked a secret: %s", logs)
	}
}

func TestSafeErrorSummaryFallsBackForSensitiveInput(t *testing.T) {
	for _, message := range []string{"token=secret", "https://user:pass@example.com", "Cookie: session=abc; other=def"} {
		if got := SafeErrorSummary(message); got != "provider operation failed" {
			t.Errorf("SafeErrorSummary(%q) = %q", message, got)
		}
	}
}

func TestTextHandlerWritesPlainTextAttributesOnOneLine(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	logger.Info("nested message", "event", "test_event", "count", 3)
	lines := textLines(t, output.String())
	if len(lines) != 1 {
		t.Fatalf("log line count = %d, want 1: %q", len(lines), output.String())
	}
	if strings.HasPrefix(lines[0], "{") {
		t.Fatalf("log line is JSON: %q", lines[0])
	}
	for _, want := range []string{"level=INFO", `msg="nested message"`, "event=test_event", "count=3"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("log line %q does not contain %q", lines[0], want)
		}
	}
}
