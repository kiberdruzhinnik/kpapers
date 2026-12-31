// Package config loads application settings from the process environment.
package config

import (
	"os"
	"strconv"
	"sync/atomic"
	"unicode/utf8"
)

const (
	DefaultDatabaseURL                       = "sqlite://kpapers.db?mode=rwc"
	DefaultMaxPDFBytes                uint64 = 25 * 1024 * 1024
	DefaultPublicBaseURL                     = "http://localhost"
	DefaultCurrentMonthRefreshSeconds        = int64(3600)
	DefaultHealthcheckURL                    = "http://127.0.0.1:8080/healthz"
	DefaultOperatorUsername                  = "operator"
)

// Lookup returns an environment value and whether the name is present.
// It is injectable so configuration parsing can be tested without changing
// the process environment.
type Lookup func(name string) (value string, present bool)

type envState uint8

const (
	envNotPresent envState = iota
	envNotUnicode
	envValue
)

// EnvValue preserves the difference between absent, non-UTF-8, and valid
// environment values. Its String method intentionally redacts valid values.
type EnvValue struct {
	state envState
	value string
}

// AsString returns the value only when it is present and valid UTF-8.
func (v EnvValue) AsString() (string, bool) {
	return v.value, v.state == envValue
}

// IsPresent reports whether the environment variable exists, including when
// its bytes are not valid UTF-8.
func (v EnvValue) IsPresent() bool {
	return v.state != envNotPresent
}

// String redacts valid environment values so formatting a config cannot leak
// passwords, proxy credentials, or signing keys.
func (v EnvValue) String() string {
	switch v.state {
	case envNotPresent:
		return "NotPresent"
	case envNotUnicode:
		return "NotUnicode"
	default:
		return "Value([redacted])"
	}
}

// AppConfig is the immutable runtime configuration snapshot.
type AppConfig struct {
	DatabaseURL                string
	MaxPDFBytes                uint64
	PublicBaseURL              string
	CurrentMonthRefreshSeconds int64
	HealthcheckURL             string
	E2EFixtureMode             bool
	E2EFixtureDir              *string
	ProxyURL                   EnvValue
	OperatorUsername           string
	OperatorPasswordHash       EnvValue
	SessionSigningKey          EnvValue
	CookieSecure               bool
}

var runtimeConfig atomic.Pointer[AppConfig]

// InitializeRuntime reads the environment once and publishes the process-wide
// config snapshot. Repeated calls return the original snapshot.
func InitializeRuntime() *AppConfig {
	if cfg := runtimeConfig.Load(); cfg != nil {
		return cfg
	}
	cfg := FromEnv()
	if runtimeConfig.CompareAndSwap(nil, &cfg) {
		return &cfg
	}
	return runtimeConfig.Load()
}

// Runtime returns the initialized process config when available. Before
// initialization, it reads the current environment without freezing a value.
func Runtime() AppConfig {
	if cfg := runtimeConfig.Load(); cfg != nil {
		return *cfg
	}
	return FromEnv()
}

// FromEnv reads settings from the process environment.
func FromEnv() AppConfig {
	return FromLookup(func(name string) (string, bool) {
		return os.LookupEnv(name)
	})
}

// FromLookup parses settings using lookup and applies the Rust application’s
// existing defaults and exact-string boolean rules.
func FromLookup(lookup Lookup) AppConfig {
	value := func(name string) EnvValue {
		raw, present := lookup(name)
		if !present {
			return EnvValue{state: envNotPresent}
		}
		if !utf8.ValidString(raw) {
			return EnvValue{state: envNotUnicode}
		}
		return EnvValue{state: envValue, value: raw}
	}
	stringOrDefault := func(name, fallback string) string {
		if raw, ok := value(name).AsString(); ok {
			return raw
		}
		return fallback
	}
	positiveUint := func(name string, fallback uint64) uint64 {
		raw, ok := value(name).AsString()
		if !ok {
			return fallback
		}
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || parsed == 0 {
			return fallback
		}
		return parsed
	}
	positiveInt := func(name string, fallback int64) int64 {
		raw, ok := value(name).AsString()
		if !ok {
			return fallback
		}
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			return fallback
		}
		return parsed
	}

	var fixtureDir *string
	if raw, present := lookup("E2E_FIXTURE_DIR"); present {
		fixtureDir = &raw
	}
	e2eFixtureMode, _ := value("E2E_FIXTURE_MODE").AsString()
	cookieSecureValue, cookieSecurePresent := value("COOKIE_SECURE").AsString()
	return AppConfig{
		DatabaseURL:                stringOrDefault("DATABASE_URL", DefaultDatabaseURL),
		MaxPDFBytes:                positiveUint("MAX_PDF_BYTES", DefaultMaxPDFBytes),
		PublicBaseURL:              stringOrDefault("PUBLIC_BASE_URL", DefaultPublicBaseURL),
		CurrentMonthRefreshSeconds: positiveInt("CURRENT_MONTH_REFRESH_SECONDS", DefaultCurrentMonthRefreshSeconds),
		HealthcheckURL:             stringOrDefault("HEALTHCHECK_URL", DefaultHealthcheckURL),
		E2EFixtureMode:             e2eFixtureMode == "true",
		E2EFixtureDir:              fixtureDir,
		ProxyURL:                   value("KPAPERS_PROXY_URL"),
		OperatorUsername:           stringOrDefault("OPERATOR_USERNAME", DefaultOperatorUsername),
		OperatorPasswordHash:       value("OPERATOR_PASSWORD_HASH"),
		SessionSigningKey:          value("SESSION_SIGNING_KEY"),
		CookieSecure:               !cookieSecurePresent || cookieSecureValue != "false",
	}
}
