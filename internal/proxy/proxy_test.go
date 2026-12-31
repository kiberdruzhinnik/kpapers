package proxy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

func ptr(value string) *string { return &value }

func TestAcceptsHTTPAndSocks5URLsWithOptionalCredentials(t *testing.T) {
	for _, raw := range []string{
		"http://proxy.example:8080",
		"http://user:secret@proxy.example:8080",
		"socks5://proxy.example:1080",
		"socks5://user:secret@proxy.example:1080",
	} {
		if _, err := ParseProxyURL(raw); err != nil {
			t.Errorf("ParseProxyURL(%q): %v", raw, err)
		}
	}
}

func TestRejectsUnsupportedOrIncompleteURLsWithoutEchoingInput(t *testing.T) {
	for _, raw := range []string{
		"https://proxy.example:443",
		"ftp://proxy.example:21",
		"http://proxy.example",
		"http://proxy.example:80",
		"http://[not-ip]:8080",
		"not a URL containing secret",
		"socks5://proxy.example:70000",
		"http://proxy.example:8080/path?token=secret",
		"http://proxy.example:8080#secret",
	} {
		_, err := ParseProxyURL(raw)
		if err == nil {
			t.Errorf("ParseProxyURL(%q) unexpectedly succeeded", raw)
			continue
		}
		if err.Error() == raw || strings.Contains(err.Error(), "secret") {
			t.Errorf("error leaked input: %q", err)
		}
	}
}

func TestSanitizedAndFormattedProxyHideCredentials(t *testing.T) {
	proxy, err := ParseProxyURL("http://alice:s3cr3t@proxy.example:8080")
	if err != nil {
		t.Fatal(err)
	}
	want := "http://redacted:redacted@proxy.example:8080/"
	if got := proxy.Sanitized(); got != want {
		t.Fatalf("sanitized = %q, want %q", got, want)
	}
	if strings.Contains(fmt.Sprintf("%v %#v", proxy, proxy), "s3cr3t") {
		t.Fatal("formatted proxy exposed credentials")
	}
	plain, err := ParseProxyURL("http://proxy.example:8080")
	if err != nil || plain.Sanitized() != "http://proxy.example:8080/" {
		t.Fatalf("plain proxy normalization = %q, err=%v", plain.Sanitized(), err)
	}
	if err := func() error {
		p, err := ParseProxyURL("socks5://alice:s3cr3t@proxy.example:1080")
		if err != nil {
			return err
		}
		if got := p.Sanitized(); got != "socks5://redacted:redacted@proxy.example:1080" {
			return fmt.Errorf("socks5 sanitized = %q", got)
		}
		return nil
	}(); err != nil {
		t.Fatal(err)
	}
}

func TestProxySanitizedMatchesGroundTruthVectors(t *testing.T) {
	var corpus struct {
		Proxies []struct {
			Input     string `json:"input"`
			Sanitized string `json:"sanitized"`
		} `json:"proxy_sanitized"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "baseline", "ground-truth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Proxies) == 0 {
		t.Fatal("Rust proxy baseline vectors are empty")
	}
	for _, tc := range corpus.Proxies {
		proxy, err := ParseProxyURL(tc.Input)
		if err != nil {
			t.Fatalf("ParseProxyURL(%q): %v", tc.Input, err)
		}
		if got := proxy.Sanitized(); got != tc.Sanitized {
			t.Errorf("Sanitized(%q) = %q, want %q", tc.Input, got, tc.Sanitized)
		}
	}
}

func TestRemovesEncodedAndDecodedCredentialsFromErrorText(t *testing.T) {
	proxy, err := ParseProxyURL("http://alice:p%40ss@proxy.example:8080")
	if err != nil {
		t.Fatal(err)
	}
	message := "request failed for http://alice:p%40ss@proxy.example:8080: p@ss"
	got := proxy.RedactText(message)
	for _, secret := range []string{"alice", "p%40ss", "p@ss"} {
		if strings.Contains(got, secret) {
			t.Errorf("redacted text %q still contains %q", got, secret)
		}
	}
	if !strings.Contains(got, "redacted") {
		t.Errorf("redacted text has no redaction marker: %q", got)
	}
}

func TestEnvironmentValidationAcceptsEmptyOrValidAndRejectsMalformedValues(t *testing.T) {
	if err := ValidateSetting(config.EnvValue{}); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{" ", "socks5://proxy.example:1080"} {
		if err := ValidateSetting(configValue(raw)); err != nil {
			t.Errorf("ValidateSetting(%q): %v", raw, err)
		}
	}
	err := ValidateSetting(configValue("http://bad.example"))
	if err == nil || err.Error() != "proxy URL must include a host and explicit port" || strings.Contains(err.Error(), "bad.example") {
		t.Fatalf("invalid environment proxy error = %v", err)
	}
	if err := ValidateSetting(config.EnvValue{}); err != nil {
		t.Fatal(err)
	}
	_, err = EnvironmentProxyURL(config.EnvValue{})
	if err != nil {
		t.Fatalf("unset environment proxy: %v", err)
	}
}

func TestResolvesFeedGlobalEnvironmentAndDirectPrecedence(t *testing.T) {
	custom, err := Resolve("custom", ptr("http://feed.example:8080"), ptr("http://global.example:8080"), ptr("socks5://environment.example:1080"))
	if err != nil || !hasHost(custom, "feed.example") {
		t.Fatalf("custom resolve = %s, err=%v", custom, err)
	}
	direct, err := Resolve("direct", nil, ptr("http://global.example:8080"), ptr("http://env.example:8080"))
	if err != nil || !direct.IsDirect() {
		t.Fatalf("direct resolve = %s, err=%v", direct, err)
	}
	global, err := Resolve("inherit", nil, ptr("http://global.example:8080"), ptr("http://env.example:8080"))
	if err != nil || !hasHost(global, "global.example") {
		t.Fatalf("global resolve = %s, err=%v", global, err)
	}
	environment, err := Resolve("inherit", nil, nil, ptr("socks5://env.example:1080"))
	if err != nil || !hasHost(environment, "env.example") {
		t.Fatalf("environment resolve = %s, err=%v", environment, err)
	}
	direct, err = Resolve("inherit", nil, nil, nil)
	if err != nil || !direct.IsDirect() {
		t.Fatalf("empty inherit resolve = %s, err=%v", direct, err)
	}
	if _, err := Resolve("invalid", nil, nil, nil); err == nil || err.Error() != "stored feed proxy mode is invalid" {
		t.Fatalf("invalid mode error = %v", err)
	}
}

func TestInvalidSelectedProxyNeverFallsThrough(t *testing.T) {
	_, err := Resolve("custom", ptr("http://invalid.example"), ptr("http://global.example:8080"), nil)
	if err == nil || err.Error() != "stored feed proxy configuration is invalid" {
		t.Fatalf("custom mode error = %v", err)
	}
	_, err = Resolve("inherit", nil, ptr("http://invalid.example"), ptr("http://env.example:8080"))
	if err == nil || err.Error() != "stored proxy configuration is invalid" {
		t.Fatalf("inherit mode error = %v", err)
	}
}

func hasHost(effective EffectiveProxy, host string) bool {
	proxy, ok := effective.Proxy()
	return ok && proxy.URL().Hostname() == host
}

func configValue(raw string) config.EnvValue {
	return config.FromLookup(func(name string) (string, bool) {
		return raw, name == "KPAPERS_PROXY_URL"
	}).ProxyURL
}
