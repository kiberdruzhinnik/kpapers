package proxy

import (
	"errors"
	"net/url"
	"strings"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

// ProxyURLError describes a proxy validation failure without echoing the
// submitted URL or credentials.
type ProxyURLError string

func (e ProxyURLError) Error() string { return string(e) }

// ProxyURL stores a validated proxy URL. Formatting it always returns the
// sanitized endpoint, never its credentials.
type ProxyURL struct {
	url *url.URL
}

func ParseProxyURL(raw string) (ProxyURL, error) {
	u, err := ParseURL(raw)
	if err != nil {
		return ProxyURL{}, ProxyURLError("proxy URL is malformed")
	}
	if u.Scheme != "http" && u.Scheme != "socks5" {
		return ProxyURL{}, ProxyURLError("proxy URL scheme must be http or socks5")
	}
	if u.Hostname() == "" {
		return ProxyURL{}, ProxyURLError("proxy URL must include a host and explicit port")
	}
	if _, ok := Port(u); !ok {
		return ProxyURL{}, ProxyURLError("proxy URL must include a host and explicit port")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return ProxyURL{}, ProxyURLError("proxy URL must not contain a query or fragment")
	}
	return ProxyURL{url: u}, nil
}

// URL returns a copy of the validated URL so callers cannot mutate the stored
// proxy endpoint.
func (p ProxyURL) URL() *url.URL {
	if p.url == nil {
		return nil
	}
	copyURL := *p.url
	return &copyURL
}

func (p ProxyURL) Sanitized() string {
	u := p.URL()
	if u == nil {
		return ""
	}
	if u.User != nil {
		username := u.User.Username()
		password, hasPassword := u.User.Password()
		if username != "" || hasPassword {
			u.User = url.UserPassword("redacted", "redacted")
		} else if password != "" {
			u.User = url.UserPassword("redacted", "redacted")
		}
	}
	return u.String()
}

func (p ProxyURL) String() string { return p.Sanitized() }

func (p ProxyURL) GoString() string { return "ProxyURL(" + p.Sanitized() + ")" }

func (p ProxyURL) RedactText(message string) string {
	u := p.URL()
	if u == nil {
		return message
	}
	redacted := strings.ReplaceAll(message, u.String(), p.Sanitized())
	if u.User == nil {
		return redacted
	}
	username := u.User.Username()
	password, hasPassword := u.User.Password()
	secrets := []string{username}
	if hasPassword {
		secrets = append(secrets, password)
	}
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		redacted = strings.ReplaceAll(redacted, secret, "[redacted]")
		encodedUsername := url.User(secret).String()
		redacted = strings.ReplaceAll(redacted, encodedUsername, "[redacted]")
		encodedPassword := strings.TrimPrefix(url.UserPassword("", secret).String(), ":")
		redacted = strings.ReplaceAll(redacted, encodedPassword, "[redacted]")
	}
	return redacted
}

// ValidateSetting checks a configured environment proxy without leaking its
// value through an error.
func ValidateSetting(value config.EnvValue) error {
	raw, ok := value.AsString()
	if !value.IsPresent() {
		return nil
	}
	if !ok {
		return ProxyURLError("proxy URL must be valid UTF-8")
	}
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	_, err := ParseProxyURL(raw)
	return err
}

// EnvironmentProxyURL converts the process setting into an optional raw URL.
// It validates UTF-8 before the caller applies feed/global/environment
// precedence, matching startup behavior in the Rust service.
func EnvironmentProxyURL(value config.EnvValue) (*string, error) {
	raw, ok := value.AsString()
	if !value.IsPresent() {
		return nil, nil
	}
	if !ok {
		return nil, ProxyResolveError("environment proxy configuration is invalid")
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	return &raw, nil
}

// ValidateEnvironment checks KPAPERS_PROXY_URL from the runtime snapshot.
func ValidateEnvironment() error {
	return ValidateSetting(config.Runtime().ProxyURL)
}

// ProxyResolveError reports a proxy selection failure without exposing the
// invalid URL value.
type ProxyResolveError string

func (e ProxyResolveError) Error() string { return string(e) }

// EffectiveProxy is either a direct connection or one explicit validated
// proxy. A nil proxy always means direct mode.
type EffectiveProxy struct {
	proxy *ProxyURL
}

func Direct() EffectiveProxy { return EffectiveProxy{} }

func Via(proxy ProxyURL) EffectiveProxy { return EffectiveProxy{proxy: &proxy} }

func (p EffectiveProxy) IsDirect() bool { return p.proxy == nil }

func (p EffectiveProxy) Proxy() (ProxyURL, bool) {
	if p.proxy == nil {
		return ProxyURL{}, false
	}
	return *p.proxy, true
}

func (p EffectiveProxy) RedactText(message string) string {
	if p.proxy == nil {
		return message
	}
	return p.proxy.RedactText(message)
}

func (p EffectiveProxy) String() string {
	if p.proxy == nil {
		return "Direct"
	}
	return "Proxy(" + p.proxy.Sanitized() + ")"
}

var errInvalidResolveMode = errors.New("stored feed proxy mode is invalid")

// Resolve applies feed proxy policy. A custom feed setting wins on its feed;
// direct disables all lower-priority values; inherit selects global, then
// environment, then direct. An invalid selected value is returned as an error
// without falling through to a lower-priority setting.
func Resolve(mode string, feedURL, globalURL, environmentURL *string) (EffectiveProxy, error) {
	switch mode {
	case "direct":
		return Direct(), nil
	case "custom":
		if feedURL == nil {
			return EffectiveProxy{}, ProxyResolveError("custom feed proxy is not configured")
		}
		parsed, err := ParseProxyURL(*feedURL)
		if err != nil {
			return EffectiveProxy{}, ProxyResolveError("stored feed proxy configuration is invalid")
		}
		return Via(parsed), nil
	case "inherit":
		for _, raw := range []*string{globalURL, environmentURL} {
			if raw == nil || strings.TrimSpace(*raw) == "" {
				continue
			}
			parsed, err := ParseProxyURL(*raw)
			if err != nil {
				return EffectiveProxy{}, ProxyResolveError("stored proxy configuration is invalid")
			}
			return Via(parsed), nil
		}
		return Direct(), nil
	default:
		return EffectiveProxy{}, errInvalidResolveMode
	}
}
