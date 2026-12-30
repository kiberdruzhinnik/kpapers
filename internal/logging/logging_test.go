package logging

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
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
	slog.SetDefault(slog.New(NewJSONHandler(&output)))
	defer slog.SetDefault(previous)
	run()
	return output.String()
}

func JSONEvents(t *testing.T, logs string) []map[string]any {
	t.Helper()
	var events []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		if line == "" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("invalid log JSON %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events
}

func TestStartupAndInitializationFailureEventsAreParseableJSON(t *testing.T) {
	logs := CaptureLogs(func() {
		Started(&net.TCPAddr{IP: net.IPv4zero, Port: 8080})
		InitializationFailed(errors.New("database unavailable"))
	})
	events := JSONEvents(t, logs)
	if len(events) != 2 {
		t.Fatalf("event count = %d, want 2", len(events))
	}
	if events[0]["level"] != "INFO" || fields(t, events[0])["event"] != "api_started" || fields(t, events[0])["address"] != "0.0.0.0:8080" {
		t.Errorf("startup event = %#v", events[0])
	}
	if events[1]["level"] != "ERROR" || fields(t, events[1])["event"] != "api_initialization_failed" || fields(t, events[1])["error"] != "database unavailable" {
		t.Errorf("failure event = %#v", events[1])
	}
}

func TestProviderFailureEventsOmitCredentialsAndSecretURLs(t *testing.T) {
	logs := CaptureLogs(func() {
		RefreshFailed("job-1", "month", "feed-1", "month-1", "provider token=plain-secret rejected https://user:pass@example.com/file.pdf?token=url-secret Authorization: Bearer header-secret password: spaced-secret")
	})
	events := JSONEvents(t, logs)
	if len(events) != 1 {
		t.Fatalf("event count = %d, want 1", len(events))
	}
	if got := fields(t, events[0])["event"]; got != "refresh_month_failed" {
		t.Fatalf("event field = %v", got)
	}
	if got := fields(t, events[0])["error"]; got != "provider rejected" {
		t.Fatalf("error summary = %v", got)
	}
	for _, secret := range []string{"plain-secret", "url-secret", "user:pass", "example.com", "https://", "Authorization", "Bearer", "header-secret", "spaced-secret"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log leaked %q: %s", secret, logs)
		}
	}
}

func TestServiceFailuresEmitSafeStructuredDetails(t *testing.T) {
	logs := CaptureLogs(func() {
		ServiceFailed("extract_document", "request failed https://files.example/a?token=signed-value http://user:proxy-password@proxy.example")
	})
	events := JSONEvents(t, logs)
	if len(events) != 1 {
		t.Fatalf("event count = %d, want 1", len(events))
	}
	got := fields(t, events[0])
	if got["event"] != "service_operation_failed" || got["operation"] != "extract_document" || got["error"] != "request failed" {
		t.Errorf("service event fields = %#v", got)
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

func TestRequestLogRecordsPathWithoutQuerySecrets(t *testing.T) {
	logs := CaptureLogs(func() {
		handler := RequestLog(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNoContent)
		}))
		request := httptest.NewRequest(http.MethodGet, "/api/login?password=query-secret", nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("response status = %d", recorder.Code)
		}
	})
	events := JSONEvents(t, logs)
	if len(events) != 1 {
		t.Fatalf("event count = %d", len(events))
	}
	got := fields(t, events[0])
	if got["event"] != "http_request" || got["method"] != "GET" || got["path"] != "/api/login" || got["status"] != float64(http.StatusNoContent) {
		t.Errorf("request event fields = %#v", got)
	}
	if strings.Contains(logs, "query-secret") || strings.Contains(logs, "password") {
		t.Fatalf("request event leaked query: %s", logs)
	}
}

func TestJSONHandlerKeepsFieldsNestedAndOmitsTarget(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(NewJSONHandler(&output))
	logger.Info("nested message", "event", "test_event", "count", 3)
	events := JSONEvents(t, output.String())
	if len(events) != 1 {
		t.Fatalf("event count = %d", len(events))
	}
	if _, ok := events[0]["target"]; ok {
		t.Fatal("target key should not be present")
	}
	if events[0]["timestamp"] == nil || fields(t, events[0])["message"] != "nested message" || fields(t, events[0])["count"] != float64(3) {
		t.Fatalf("JSON event = %#v", events[0])
	}
}

func fields(t *testing.T, event map[string]any) map[string]any {
	t.Helper()
	got, ok := event["fields"].(map[string]any)
	if !ok {
		t.Fatalf("fields is not an object: %#v", event["fields"])
	}
	return got
}
