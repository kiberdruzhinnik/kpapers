package domain

import "testing"

func TestFeedInputAcceptsNonblankNamesAndPositiveIntervals(t *testing.T) {
	for _, tc := range []struct {
		name     string
		interval *int64
		want     bool
	}{{" Ada ", nil, true}, {"Ada", i64ptr(1), true}, {"Ada", i64ptr(86400), true}, {" \t\n ", nil, false}, {"", i64ptr(3600), false}, {"Ada", i64ptr(0), false}, {"Ada", i64ptr(-1), false}} {
		if got := ValidFeedInput(tc.name, tc.interval); got != tc.want {
			t.Errorf("ValidFeedInput(%q,%v) = %t, want %t", tc.name, tc.interval, got, tc.want)
		}
	}
}

func TestYearAndMonthRangesMatchCalendar(t *testing.T) {
	for _, value := range []int64{1, 2026, 9999} {
		if !ValidYear(value) {
			t.Errorf("year %d should be valid", value)
		}
	}
	for _, value := range []int64{minInt64, -1, 0, 10000, maxInt64} {
		if ValidYear(value) {
			t.Errorf("year %d should be invalid", value)
		}
	}
	for _, value := range []int64{1, 12} {
		if !ValidMonth(value) {
			t.Errorf("month %d should be valid", value)
		}
	}
	for _, value := range []int64{minInt64, -1, 0, 13, maxInt64} {
		if ValidMonth(value) {
			t.Errorf("month %d should be invalid", value)
		}
	}
}

func TestSearchInputRequiresTermAndSupportedYear(t *testing.T) {
	for _, tc := range []struct {
		term string
		year int64
		want bool
	}{{" coffee ", 2026, true}, {"coffee", 1, true}, {"coffee", 9999, true}, {"", 2026, false}, {" \t\n ", 2026, false}, {"coffee", 0, false}, {"coffee", 10000, false}} {
		if got := ValidSearchInput(tc.term, tc.year); got != tc.want {
			t.Errorf("ValidSearchInput(%q,%d) = %t, want %t", tc.term, tc.year, got, tc.want)
		}
	}
}

func TestDiscoveryIntervalStaysWithinBounds(t *testing.T) {
	for _, value := range []int64{MinDiscoveryIntervalSeconds, 3600, MaxDiscoveryIntervalSeconds} {
		if !ValidDiscoveryInterval(value) {
			t.Errorf("discovery interval %d should be valid", value)
		}
	}
	for _, value := range []int64{minInt64, -1, 0, 59, MaxDiscoveryIntervalSeconds + 1, maxInt64} {
		if ValidDiscoveryInterval(value) {
			t.Errorf("discovery interval %d should be invalid", value)
		}
	}
}

func TestPromotionOverrideAcceptsOnlySupportedValues(t *testing.T) {
	for _, value := range []*string{nil, strptr(OverrideInclude), strptr(OverrideExclude)} {
		if !ValidPromotionOverride(value) {
			t.Errorf("override %v should be valid", value)
		}
	}
	for _, value := range []string{"", "automatic", "publish", "INCLUDE"} {
		if ValidPromotionOverride(strptr(value)) {
			t.Errorf("override %q should be invalid", value)
		}
	}
}

func TestManualThreadURLsAcceptOnlySkladchikThreadLinks(t *testing.T) {
	for _, value := range []string{
		"https://hq017.skladchik.org/threads/topic.123/",
		"https://v32.skladchik.org/threads/topic.123/",
		"https://skladchik.org/threads/topic.123/",
	} {
		if !ValidManualThreadURL(value) {
			t.Errorf("manual thread URL %q should be valid", value)
		}
	}
	for _, value := range []string{
		"http://hq017.skladchik.org/threads/topic.123/",
		"https://example.org/threads/topic.123/",
		"https://hq017.skladchik.org/search/123/",
		"https://hq017.skladchik.org/threads/",
		"https://hq017.skladchik.org/threads//",
		"https://user@hq017.skladchik.org/threads/topic.123/",
		"https://user:pass@hq017.skladchik.org/threads/topic.123/",
		"not a url",
	} {
		if ValidManualThreadURL(value) {
			t.Errorf("manual thread URL %q should be invalid", value)
		}
	}
}

func TestPercentHelpersMatchProviderEncoding(t *testing.T) {
	if got := PercentEncodeNonAlpha("A z-._~é"); got != "A%20z%2D%2E%5F%7E%C3%A9" {
		t.Fatalf("encoded value = %q", got)
	}
	if got := PercentDecodeLossy("a+b%20c%FF%2"); got != "a+b c\uFFFD%2" {
		t.Fatalf("decoded value = %q", got)
	}
}

func i64ptr(value int64) *int64 { return &value }

const (
	minInt64 = -1 << 63
	maxInt64 = 1<<63 - 1
)
