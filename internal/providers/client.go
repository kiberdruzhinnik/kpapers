// Package providers contains outbound HTTP clients and provider integrations.
package providers

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	xproxy "golang.org/x/net/proxy"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

// NewHTTPClient builds a provider client with an explicit proxy policy. A
// direct policy leaves Transport.Proxy nil, which means environment proxy
// variables are ignored. Compression stays disabled so callers see the exact
// response bytes and can inspect Content-Encoding themselves.
func NewHTTPClient(timeout time.Duration, effective proxy.EffectiveProxy) (*http.Client, error) {
	transport := &http.Transport{
		DisableCompression: true,
		ForceAttemptHTTP2:  true,
	}
	if endpoint, ok := effective.Proxy(); ok {
		proxyURL := endpoint.URL()
		if proxyURL == nil {
			return nil, errors.New("proxy URL is not configured")
		}
		switch proxyURL.Scheme {
		case "http":
			transport.Proxy = http.ProxyURL(proxyURL)
		case "socks5":
			var auth *xproxy.Auth
			if proxyURL.User != nil {
				username := proxyURL.User.Username()
				password, hasPassword := proxyURL.User.Password()
				if hasPassword || username != "" {
					auth = &xproxy.Auth{User: username, Password: password}
				}
			}
			dialer, err := xproxy.SOCKS5("tcp", proxyURL.Host, auth, &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second})
			if err != nil {
				return nil, err
			}
			transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if contextDialer, ok := dialer.(xproxy.ContextDialer); ok {
					return contextDialer.DialContext(ctx, network, address)
				}
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				return dialer.Dial(network, address)
			}
		default:
			return nil, errors.New("unsupported proxy scheme")
		}
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

// NewProviderHTTPClient adds the provider-specific HTTPS redirect allowlist
// used for API requests. A redirect outside the allowlist is returned as the
// last response, matching the Rust client's redirect-stop policy.
func NewProviderHTTPClient(provider string, timeout time.Duration, effective proxy.EffectiveProxy) (*http.Client, error) {
	client, err := NewHTTPClient(timeout, effective)
	if err != nil {
		return nil, err
	}
	client.CheckRedirect = func(request *http.Request, previous []*http.Request) error {
		if len(previous) > 5 || !providerRedirectAllowed(provider, request.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return client, nil
}

func providerRedirectAllowed(provider string, target *url.URL) bool {
	if target == nil || !strings.EqualFold(target.Scheme, "https") {
		return false
	}
	if port := target.Port(); port != "" && port != "443" {
		return false
	}
	host := strings.ToLower(target.Hostname())
	var exact []string
	var suffixes []string
	switch provider {
	case "yandex":
		exact = []string{"cloud-api.yandex.net", "disk.yandex.ru", "storage.yandex.net"}
		suffixes = []string{"disk.yandex.ru", "storage.yandex.net"}
	case "mail":
		exact = []string{"cloud.mail.ru", "datacloudmail.ru"}
		suffixes = []string{"cloud.mail.ru", "datacloudmail.ru"}
	default:
		return false
	}
	for _, domain := range exact {
		if host == domain {
			return true
		}
	}
	for _, domain := range suffixes {
		if strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// ProxyURL returns a parsed URL for provider code that needs the configured
// endpoint itself. The returned URL contains credentials and must not be
// included in logs.
func ProxyURL(effective proxy.EffectiveProxy) (*url.URL, bool) {
	endpoint, ok := effective.Proxy()
	if !ok {
		return nil, false
	}
	return endpoint.URL(), true
}
