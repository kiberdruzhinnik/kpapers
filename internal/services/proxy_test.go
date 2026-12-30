package services

import (
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

func TestResolveEffectiveProxyUsesEnvironmentAfterGlobal(t *testing.T) {
	global := "http://global.example:8080"
	environment := config.FromLookup(func(name string) (string, bool) {
		return "socks5://environment.example:1080", name == "KPAPERS_PROXY_URL"
	}).ProxyURL
	effective, err := ResolveEffectiveProxy("inherit", nil, &global, environment)
	if err != nil {
		t.Fatal(err)
	}
	selected, ok := effective.Proxy()
	if !ok || selected.URL().Hostname() != "global.example" {
		t.Fatalf("effective proxy = %v", effective)
	}
}

func TestResolveEffectiveProxyRejectsNonUTF8Environment(t *testing.T) {
	environment := config.FromLookup(func(name string) (string, bool) {
		return string([]byte{0xff}), name == "KPAPERS_PROXY_URL"
	}).ProxyURL
	if _, err := ResolveEffectiveProxy("inherit", nil, nil, environment); err == nil || err.Error() != "environment proxy configuration is invalid" {
		t.Fatalf("environment validation error = %v", err)
	}
}
