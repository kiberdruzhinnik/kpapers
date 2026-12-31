package db

import (
	"errors"
	"strings"
	"time"
)

// ParseTimestamp reads the timestamp representations already present in the
// Rust SQLite database: naive SQL timestamps are UTC, and RFC3339 timestamps
// may use Z or an explicit UTC offset.
func ParseTimestamp(value string) (time.Time, error) {
	if strings.Contains(value, "T") {
		if !strings.HasSuffix(value, "Z") && !strings.HasSuffix(value, "+00:00") {
			return time.Time{}, errors.New("timestamp must use UTC Z or +00:00 offset")
		}
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return time.Time{}, err
		}
		return parsed.UTC(), nil
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.UTC)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

// FormatTimestamp mirrors chrono's Utc::now().to_rfc3339() representation.
// Fractional precision is rendered as 3, 6, or 9 digits and whole seconds
// omit the fraction, always ending with +00:00.
func FormatTimestamp(value time.Time) string {
	value = value.UTC()
	formatted := value.Format("2006-01-02T15:04:05")
	nanoseconds := value.Nanosecond()
	switch {
	case nanoseconds == 0:
	case nanoseconds%1_000_000 == 0:
		formatted += value.Format(".000")
	case nanoseconds%1_000 == 0:
		formatted += value.Format(".000000")
	default:
		formatted += value.Format(".000000000")
	}
	return formatted + "+00:00"
}
