package db

import (
	"testing"
	"time"
)

func TestParseTimestampReadsSQLAndRustRFC3339Forms(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  time.Time
	}{
		{"2026-12-30 14:15:16", time.Date(2026, 12, 30, 14, 15, 16, 0, time.UTC)},
		{"2026-12-30T14:15:16Z", time.Date(2026, 12, 30, 14, 15, 16, 0, time.UTC)},
		{"2026-12-30T14:15:16+00:00", time.Date(2026, 12, 30, 14, 15, 16, 0, time.UTC)},
		{"2026-12-30T14:15:16.123Z", time.Date(2026, 12, 30, 14, 15, 16, 123_000_000, time.UTC)},
		{"2026-12-30T14:15:16.123456+00:00", time.Date(2026, 12, 30, 14, 15, 16, 123_456_000, time.UTC)},
		{"2026-12-30T14:15:16.123456789Z", time.Date(2026, 12, 30, 14, 15, 16, 123_456_789, time.UTC)},
	} {
		got, err := ParseTimestamp(tc.value)
		if err != nil {
			t.Errorf("ParseTimestamp(%q): %v", tc.value, err)
			continue
		}
		if !got.Equal(tc.want) || got.Location() != time.UTC {
			t.Errorf("ParseTimestamp(%q) = %s (%s), want %s UTC", tc.value, got, got.Location(), tc.want)
		}
	}
}

func TestParseTimestampRejectsInvalidOrNonUTCValues(t *testing.T) {
	for _, value := range []string{"", "2026-13-30 14:15:16", "2026-12-30T14:15:16+03:00", "not a timestamp"} {
		if _, err := ParseTimestamp(value); err == nil {
			t.Errorf("ParseTimestamp(%q) unexpectedly succeeded", value)
		}
	}
}

func TestFormatTimestampMatchesChronoAutoSI(t *testing.T) {
	for _, tc := range []struct {
		nanoseconds int
		want        string
	}{
		{0, "2026-12-30T14:15:16+00:00"},
		{123_000_000, "2026-12-30T14:15:16.123+00:00"},
		{123_456_000, "2026-12-30T14:15:16.123456+00:00"},
		{123_456_789, "2026-12-30T14:15:16.123456789+00:00"},
	} {
		// A non-UTC input must be converted to the UTC instant before writing
		// the chrono-compatible +00:00 representation.
		value := time.Date(2026, 12, 30, 15, 15, 16, tc.nanoseconds, time.FixedZone("offset", 3600))
		if got := FormatTimestamp(value); got != tc.want {
			t.Errorf("FormatTimestamp(%d) = %q, want %q", tc.nanoseconds, got, tc.want)
		}
	}
}

func TestTimestampFormatPreservesSQLOrdering(t *testing.T) {
	values := []time.Time{
		time.Date(2026, 12, 30, 14, 15, 16, 0, time.UTC),
		time.Date(2026, 12, 30, 14, 15, 16, 1_000_000, time.UTC),
		time.Date(2026, 12, 30, 14, 15, 17, 0, time.UTC),
	}
	previous := ""
	for _, value := range values {
		formatted := FormatTimestamp(value)
		if previous != "" && formatted <= previous {
			t.Fatalf("formatted timestamps are not increasing: %q <= %q", formatted, previous)
		}
		previous = formatted
	}
}
