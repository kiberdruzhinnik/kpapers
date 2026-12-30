package domain

import (
	"net/url"
	"strings"
)

const (
	MinDiscoveryIntervalSeconds int64 = 60
	MaxDiscoveryIntervalSeconds int64 = 7 * 24 * 60 * 60
)

func ValidFeedInput(displayName string, refreshIntervalSeconds *int64) bool {
	return strings.TrimSpace(displayName) != "" && (refreshIntervalSeconds == nil || *refreshIntervalSeconds > 0)
}

func ValidYear(year int64) bool { return year >= 1 && year <= 9999 }

func ValidMonth(month int64) bool { return month >= 1 && month <= 12 }

func ValidSearchInput(term string, year int64) bool {
	return strings.TrimSpace(term) != "" && ValidYear(year)
}

func ValidDiscoveryInterval(seconds int64) bool {
	return seconds >= MinDiscoveryIntervalSeconds && seconds <= MaxDiscoveryIntervalSeconds
}

func ValidPromotionOverride(value *string) bool {
	return value == nil || *value == OverrideInclude || *value == OverrideExclude
}

func ValidManualThreadURL(value string) bool {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || strings.ToLower(u.Scheme) != "https" {
		return false
	}
	if u.User != nil {
		if u.User.Username() != "" {
			return false
		}
		if _, present := u.User.Password(); present {
			return false
		}
	}
	host := strings.ToLower(u.Hostname())
	if host != "skladchik.org" && !strings.HasSuffix(host, ".skladchik.org") {
		return false
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	return len(segments) >= 2 && segments[0] == "threads" && segments[1] != ""
}
