package config

import (
	"fmt"
	"testing"
)

func config(values map[string]string) AppConfig {
	return FromLookup(func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	})
}

func TestDefaultsMatchCurrentEnvironmentRules(t *testing.T) {
	got := config(nil)
	if got.DatabaseURL != DefaultDatabaseURL || got.MaxPDFBytes != DefaultMaxPDFBytes {
		t.Fatalf("database/max PDF defaults = %q/%d", got.DatabaseURL, got.MaxPDFBytes)
	}
	if got.PublicBaseURL != DefaultPublicBaseURL || got.CurrentMonthRefreshSeconds != DefaultCurrentMonthRefreshSeconds {
		t.Fatalf("public/refresh defaults = %q/%d", got.PublicBaseURL, got.CurrentMonthRefreshSeconds)
	}
	if got.HealthcheckURL != DefaultHealthcheckURL || got.E2EFixtureMode || got.E2EFixtureDir != nil {
		t.Fatalf("healthcheck/fixture defaults = %q/%t/%v", got.HealthcheckURL, got.E2EFixtureMode, got.E2EFixtureDir)
	}
	if got.ProxyURL.String() != "NotPresent" || got.OperatorUsername != DefaultOperatorUsername {
		t.Fatalf("proxy/operator defaults = %s/%q", got.ProxyURL, got.OperatorUsername)
	}
	if got.OperatorPasswordHash.String() != "NotPresent" || got.SessionSigningKey.String() != "NotPresent" || !got.CookieSecure {
		t.Fatalf("auth defaults = %s/%s/%t", got.OperatorPasswordHash, got.SessionSigningKey, got.CookieSecure)
	}
}

func TestReadsCurrentEnvironmentNamesAndValues(t *testing.T) {
	got := config(map[string]string{
		"DATABASE_URL":                  "sqlite://test.db",
		"MAX_PDF_BYTES":                 "1024",
		"PUBLIC_BASE_URL":               "https://example.test",
		"CURRENT_MONTH_REFRESH_SECONDS": "90",
		"HEALTHCHECK_URL":               "http://health.test/healthz",
		"E2E_FIXTURE_MODE":              "true",
		"E2E_FIXTURE_DIR":               "/tmp/fixtures",
		"KPAPERS_PROXY_URL":             "http://provider:secret@127.0.0.1:8080",
		"OPERATOR_USERNAME":             "admin",
		"OPERATOR_PASSWORD_HASH":        "hash",
		"SESSION_SIGNING_KEY":           "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk",
		"COOKIE_SECURE":                 "false",
	})
	if got.DatabaseURL != "sqlite://test.db" || got.MaxPDFBytes != 1024 || got.PublicBaseURL != "https://example.test" {
		t.Fatalf("database/max/public values = %q/%d/%q", got.DatabaseURL, got.MaxPDFBytes, got.PublicBaseURL)
	}
	if got.CurrentMonthRefreshSeconds != 90 || got.HealthcheckURL != "http://health.test/healthz" || !got.E2EFixtureMode {
		t.Fatalf("refresh/health/fixture values = %d/%q/%t", got.CurrentMonthRefreshSeconds, got.HealthcheckURL, got.E2EFixtureMode)
	}
	if got.E2EFixtureDir == nil || *got.E2EFixtureDir != "/tmp/fixtures" {
		t.Fatalf("fixture dir = %v", got.E2EFixtureDir)
	}
	if proxy, ok := got.ProxyURL.AsString(); !ok || proxy != "http://provider:secret@127.0.0.1:8080" {
		t.Fatalf("proxy = %q, present=%t", proxy, ok)
	}
	if got.OperatorUsername != "admin" || got.OperatorPasswordHash.String() != "Value([redacted])" || got.SessionSigningKey.String() != "Value([redacted])" || got.CookieSecure {
		t.Fatalf("operator/auth values = %q/%s/%s/%t", got.OperatorUsername, got.OperatorPasswordHash, got.SessionSigningKey, got.CookieSecure)
	}
	if fmt.Sprint(got.ProxyURL) != "Value([redacted])" {
		t.Fatalf("proxy string leaks or has wrong representation: %q", got.ProxyURL.String())
	}
}

func TestInvalidSizeAndRefreshValuesFallBackToDefaults(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "abc", "184467440737095516160000000000000"} {
		t.Run(fmt.Sprintf("value_%q", value), func(t *testing.T) {
			got := config(map[string]string{"MAX_PDF_BYTES": value})
			if got.MaxPDFBytes != DefaultMaxPDFBytes {
				t.Errorf("MAX_PDF_BYTES=%q got %d", value, got.MaxPDFBytes)
			}
			got = config(map[string]string{"CURRENT_MONTH_REFRESH_SECONDS": value})
			if got.CurrentMonthRefreshSeconds != DefaultCurrentMonthRefreshSeconds {
				t.Errorf("CURRENT_MONTH_REFRESH_SECONDS=%q got %d", value, got.CurrentMonthRefreshSeconds)
			}
		})
	}
}

func TestRefreshIntervalParserUsesOnlyPositiveIntegerValues(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int64
	}{{"1", 1}, {"86400", 86400}} {
		got := config(map[string]string{"CURRENT_MONTH_REFRESH_SECONDS": tc.value})
		if got.CurrentMonthRefreshSeconds != tc.want {
			t.Errorf("value %q got %d, want %d", tc.value, got.CurrentMonthRefreshSeconds, tc.want)
		}
	}
	for _, value := range []string{"", "0", "-1", "1.5", "abc", "9223372036854775808"} {
		got := config(map[string]string{"CURRENT_MONTH_REFRESH_SECONDS": value})
		if got.CurrentMonthRefreshSeconds != DefaultCurrentMonthRefreshSeconds {
			t.Errorf("invalid value %q got %d", value, got.CurrentMonthRefreshSeconds)
		}
	}
}

func TestCookieSecureIsDisabledOnlyByExactFalse(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"false", false}, {"FALSE", true}, {"0", true}, {"true", true}, {" false", true}, {"", true}} {
		got := config(map[string]string{"COOKIE_SECURE": tc.value})
		if got.CookieSecure != tc.want {
			t.Errorf("COOKIE_SECURE=%q got %t, want %t", tc.value, got.CookieSecure, tc.want)
		}
	}
}

func TestFixtureModeRequiresExactTrue(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"true", true}, {"TRUE", false}, {"1", false}, {"", false}} {
		got := config(map[string]string{"E2E_FIXTURE_MODE": tc.value})
		if got.E2EFixtureMode != tc.want {
			t.Errorf("E2E_FIXTURE_MODE=%q got %t, want %t", tc.value, got.E2EFixtureMode, tc.want)
		}
	}
}

func TestInvalidUTF8FallsBackExceptFixturePath(t *testing.T) {
	bad := string([]byte{0xff})
	values := map[string]string{}
	for _, name := range []string{
		"DATABASE_URL", "PUBLIC_BASE_URL", "HEALTHCHECK_URL", "MAX_PDF_BYTES",
		"CURRENT_MONTH_REFRESH_SECONDS", "E2E_FIXTURE_MODE", "E2E_FIXTURE_DIR",
		"KPAPERS_PROXY_URL", "OPERATOR_USERNAME", "OPERATOR_PASSWORD_HASH",
		"SESSION_SIGNING_KEY", "COOKIE_SECURE",
	} {
		values[name] = bad
	}
	got := FromLookup(func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	})
	if got.DatabaseURL != DefaultDatabaseURL || got.MaxPDFBytes != DefaultMaxPDFBytes || got.PublicBaseURL != DefaultPublicBaseURL {
		t.Errorf("invalid UTF-8 defaults = %q/%d/%q", got.DatabaseURL, got.MaxPDFBytes, got.PublicBaseURL)
	}
	if got.CurrentMonthRefreshSeconds != DefaultCurrentMonthRefreshSeconds || got.HealthcheckURL != DefaultHealthcheckURL || got.E2EFixtureMode {
		t.Errorf("invalid UTF-8 refresh/health/fixture = %d/%q/%t", got.CurrentMonthRefreshSeconds, got.HealthcheckURL, got.E2EFixtureMode)
	}
	if got.E2EFixtureDir == nil || *got.E2EFixtureDir != bad {
		t.Errorf("raw fixture path bytes were not preserved: %v", got.E2EFixtureDir)
	}
	if got.ProxyURL.String() != "NotUnicode" || got.OperatorPasswordHash.String() != "NotUnicode" || got.SessionSigningKey.String() != "NotUnicode" || got.OperatorUsername != DefaultOperatorUsername || !got.CookieSecure {
		t.Errorf("invalid UTF-8 secret/default handling mismatch")
	}
}

func TestInitializeRuntimeReturnsStableSnapshot(t *testing.T) {
	first := InitializeRuntime()
	second := InitializeRuntime()
	if first != second {
		t.Fatal("runtime config was initialized more than once")
	}
}
