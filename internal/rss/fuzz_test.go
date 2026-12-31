package rss

import "testing"

func FuzzRSSDateParsing(f *testing.F) {
	for _, seed := range []string{
		"2026-12-25",
		"2026.12.25",
		"20261225",
		"2026-12-25T01:02:03Z",
		"2026-12-25 01:02:03",
		"not a date",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		_, _ = parsePublicationDate(value)
		_, _ = parseDate(value)
		_ = xmlEscape(value)
	})
}
