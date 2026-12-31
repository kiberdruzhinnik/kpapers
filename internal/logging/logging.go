// Package logging configures plain-text application event logging.
package logging

import (
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
)

// Init installs the process-wide plain-text logger on stdout.
func Init() {
	InitWithWriter(os.Stdout)
}

// InitWithWriter installs the process-wide plain-text logger on the provided stream.
func InitWithWriter(writer io.Writer) {
	slog.SetDefault(slog.New(slog.NewTextHandler(writer, nil)))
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
