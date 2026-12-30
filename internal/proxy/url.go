// Package proxy validates proxy URLs and resolves request proxy policy.
package proxy

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ParseURL normalizes the URL details used by the Rust url crate: canonical
// default ports are omitted, hosts are lowercase, and HTTP(S) URLs without a
// path serialize with a trailing slash. SOCKS5 port 1080 remains explicit.
func ParseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Host == "" {
		return u, nil
	}
	hostname := strings.ToLower(u.Hostname())
	port := u.Port()
	if port != "" && isDefaultPort(u.Scheme, port) {
		port = ""
	}
	if strings.Contains(hostname, ":") {
		if port == "" {
			u.Host = "[" + hostname + "]"
		} else {
			u.Host = net.JoinHostPort(hostname, port)
		}
	} else if port == "" {
		u.Host = hostname
	} else {
		u.Host = hostname + ":" + port
	}
	if u.Path == "" && u.Opaque == "" && (u.Scheme == "http" || u.Scheme == "https") {
		u.Path = "/"
		u.RawPath = ""
	}
	return u, nil
}

// Port returns the explicit non-default port, or false when URL serialization
// would omit the port as a scheme default.
func Port(u *url.URL) (uint16, bool) {
	if u == nil || u.Port() == "" {
		return 0, false
	}
	parsed, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil {
		return 0, false
	}
	return uint16(parsed), true
}

func isDefaultPort(scheme, port string) bool {
	switch strings.ToLower(scheme) {
	case "http", "ws":
		return port == "80"
	case "https", "wss":
		return port == "443"
	default:
		return false
	}
}
