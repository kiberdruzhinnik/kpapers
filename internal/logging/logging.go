// Package logging writes structured application events to stdout.
package logging

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// JSONHandler writes the tracing-compatible JSON envelope used by the API:
// timestamp, uppercase level, and nested structured fields.
type JSONHandler struct {
	writer io.Writer
	mu     *sync.Mutex
	attrs  []slog.Attr
	groups []string
}

func NewJSONHandler(writer io.Writer) *JSONHandler {
	return &JSONHandler{writer: writer, mu: &sync.Mutex{}}
}

func (h *JSONHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *JSONHandler) Handle(_ context.Context, record slog.Record) error {
	fields := map[string]any{"message": record.Message}
	for _, attr := range h.attrs {
		addAttr(fields, h.groups, attr)
	}
	record.Attrs(func(attr slog.Attr) bool {
		addAttr(fields, h.groups, attr)
		return true
	})
	timestamp := record.Time
	if timestamp.IsZero() {
		timestamp = time.Now()
	}
	line := map[string]any{
		"timestamp": timestamp.UTC().Format(time.RFC3339Nano),
		"level":     strings.ToUpper(record.Level.String()),
		"fields":    fields,
	}
	encoded, err := json.Marshal(line)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err = h.writer.Write(append(encoded, '\n'))
	return err
}

func (h *JSONHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := h.clone()
	clone.attrs = append(clone.attrs, attrs...)
	return clone
}

func (h *JSONHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	clone := h.clone()
	clone.groups = append(clone.groups, name)
	return clone
}

func (h *JSONHandler) clone() *JSONHandler {
	return &JSONHandler{
		writer: h.writer,
		mu:     h.mu,
		attrs:  append([]slog.Attr(nil), h.attrs...),
		groups: append([]string(nil), h.groups...),
	}
}

func addAttr(fields map[string]any, groups []string, attr slog.Attr) {
	attr.Value = attr.Value.Resolve()
	if attr.Key == "" {
		return
	}
	parent := fields
	for _, group := range groups {
		child, ok := parent[group].(map[string]any)
		if !ok {
			child = make(map[string]any)
			parent[group] = child
		}
		parent = child
	}
	if attr.Value.Kind() == slog.KindGroup {
		group := make(map[string]any)
		for _, child := range attr.Value.Group() {
			addAttr(group, nil, child)
		}
		parent[attr.Key] = group
		return
	}
	parent[attr.Key] = attr.Value.Any()
}

// Init installs the process-wide JSON logger on stdout.
func Init() {
	InitWithWriter(os.Stdout)
}

// InitWithWriter installs the process-wide JSON logger on the provided stream.
func InitWithWriter(writer io.Writer) {
	slog.SetDefault(slog.New(NewJSONHandler(writer)))
}

func Started(address net.Addr) {
	slog.Info("API started", "event", "api_started", "address", address.String())
}

func InitializationFailed(err error) {
	slog.Error("API initialization failed", "event", "api_initialization_failed", "error", err.Error())
}

func ServiceFailed(operation, err string) {
	slog.Error("service operation failed", "event", "service_operation_failed", "operation", operation, "error", SafeErrorSummary(err))
}

func RefreshFailed(jobID, scope, feedID, monthID, err string) {
	slog.Error("scheduled refresh failed",
		"event", "refresh_month_failed",
		"operation", "refresh_month",
		"job_id", jobID,
		"scope", scope,
		"feed_id", feedID,
		"month_id", monthID,
		"error", SafeErrorSummary(err),
	)
}

// SafeErrorSummary keeps a bounded diagnostic summary and drops URL and
// credential-shaped tokens before they can be written to logs.
func SafeErrorSummary(message string) string {
	kept := make([]string, 0, 16)
	skip := 0
	dropRest := false
	for _, token := range strings.Fields(message) {
		if skip > 0 {
			skip--
			continue
		}
		if dropRest {
			continue
		}
		lower := strings.ToLower(token)
		label := strings.TrimRight(lower, ":;,")
		if label == "cookie" || label == "set-cookie" {
			dropRest = true
			continue
		}
		if label == "authorization" || label == "proxy-authorization" {
			skip = 2
			continue
		}
		switch label {
		case "password", "passwd", "secret", "token", "api-key", "api_key", "key", "bearer", "basic":
			skip = 1
			continue
		}
		if looksSensitive(lower) {
			continue
		}
		kept = append(kept, token)
		if len(kept) == 16 {
			break
		}
	}
	summary := strings.Join(kept, " ")
	if summary == "" {
		return "provider operation failed"
	}
	runes := []rune(summary)
	if len(runes) > 200 {
		return string(runes[:200]) + "..."
	}
	return summary
}

func looksSensitive(token string) bool {
	for _, marker := range []string{"://", "@", "token=", "password=", "secret=", "key="} {
		if strings.Contains(token, marker) {
			return true
		}
	}
	return false
}

// RequestLog logs request completion using URL.Path only, omitting query
// strings, request headers, cookies, and body contents.
func RequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		tracked := &statusWriter{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(tracked, request)
		slog.Info("request completed",
			"event", "http_request",
			"method", request.Method,
			"path", request.URL.Path,
			"status", tracked.status,
			"duration_ms", uint64(time.Since(started).Milliseconds()),
		)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.wrote = true
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(data []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}
