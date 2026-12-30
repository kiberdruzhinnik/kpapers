package db

import (
	"errors"
	"net/url"
	"strings"
)

const (
	busyTimeoutPragma = "busy_timeout(5000)"
	foreignKeysPragma = "foreign_keys(1)"
	tempStorePragma   = "temp_store(1)"
)

// SQLiteDSN translates the sqlx-style SQLite URL accepted by the Rust service
// into a modernc file DSN and applies the verified connection pragmas.
func SQLiteDSN(databaseURL string) (string, error) {
	value := strings.TrimSpace(databaseURL)
	if value == "" {
		return "", errors.New("SQLite database URL is empty")
	}
	if value == ":memory:" || value == "sqlite::memory:" {
		value = "file::memory:?cache=shared"
	} else if strings.HasPrefix(value, "sqlite://") {
		value = "file:" + strings.TrimPrefix(value, "sqlite://")
	} else if !strings.HasPrefix(value, "file:") {
		return "", errors.New("SQLite database URL must use sqlite:// or file:")
	}
	if strings.Contains(value, "#") {
		return "", errors.New("SQLite database URL must not contain a fragment")
	}
	base, rawQuery, hasQuery := strings.Cut(value, "?")
	query := make(url.Values)
	if hasQuery {
		parsed, err := url.ParseQuery(rawQuery)
		if err != nil {
			return "", errors.New("SQLite database URL has an invalid query")
		}
		query = parsed
	}
	pragmas := query["_pragma"]
	kept := pragmas[:0]
	for _, pragma := range pragmas {
		lower := strings.ToLower(pragma)
		name := strings.SplitN(lower, "(", 2)[0]
		if name == "busy_timeout" || name == "foreign_keys" || name == "temp_store" {
			continue
		}
		kept = append(kept, pragma)
	}
	query["_pragma"] = kept
	query.Del("_busy_timeout")
	query.Del("_foreign_keys")
	query.Add("_pragma", busyTimeoutPragma)
	query.Add("_pragma", foreignKeysPragma)
	query.Add("_pragma", tempStorePragma)
	if query.Get("mode") == "" && !strings.Contains(base, ":memory:") {
		query.Set("mode", "rwc")
	}
	if strings.Contains(base, ":memory:") {
		query.Set("cache", "shared")
	}
	return base + "?" + query.Encode(), nil
}

func isMemoryDSN(dsn string) bool {
	base, rawQuery, _ := strings.Cut(dsn, "?")
	query, _ := url.ParseQuery(rawQuery)
	return strings.Contains(base, ":memory:") || query.Get("mode") == "memory"
}
