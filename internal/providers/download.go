package providers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

const (
	maxDownloadRedirects = 5
	dnsLookupTimeout     = 10 * time.Second
	downloadHopTimeout   = 60 * time.Second
)

var blockedIPv4Prefixes = mustPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
	"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
	"192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
)

var allowedIPv6Prefix = netip.MustParsePrefix("2000::/3")
var blockedIPv6Prefixes = mustPrefixes("2001::/23", "2001:db8::/32", "2002::/16")

func mustPrefixes(values ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		prefixes = append(prefixes, netip.MustParsePrefix(value))
	}
	return prefixes
}

// ValidateDownloadURLShape enforces the protocol and credential rules before
// DNS resolution or outbound connection setup.
func ValidateDownloadURLShape(value *url.URL) (string, uint16, error) {
	if value == nil || !strings.EqualFold(value.Scheme, "https") {
		return "", 0, errors.New("download URL must use HTTPS")
	}
	if value.User != nil {
		return "", 0, errors.New("download URL must not contain credentials")
	}
	host := value.Hostname()
	if host == "" {
		return "", 0, errors.New("download URL has no host")
	}
	portText := value.Port()
	if portText == "" {
		portText = "443"
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return "", 0, errors.New("download URL has no port")
	}
	return host, uint16(port), nil
}

// IsPublicAddress implements the application's explicit public-address policy.
func IsPublicAddress(address netip.Addr) bool {
	if !address.IsValid() {
		return false
	}
	address = address.Unmap()
	if address.Is4() {
		for _, prefix := range blockedIPv4Prefixes {
			if prefix.Contains(address) {
				return false
			}
		}
		return true
	}
	if !address.Is6() || !allowedIPv6Prefix.Contains(address) {
		return false
	}
	for _, prefix := range blockedIPv6Prefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

// ResolvePublicAddresses resolves a download host and rejects the entire host
// when any returned address is not public.
func ResolvePublicAddresses(ctx context.Context, host string, port uint16) ([]netip.Addr, error) {
	if address, err := netip.ParseAddr(host); err == nil {
		address = address.Unmap()
		if !IsPublicAddress(address) {
			return nil, errors.New("download host resolves to a private or non-public address")
		}
		return []netip.Addr{address}, nil
	}
	lookupContext, cancel := context.WithTimeout(ctx, dnsLookupTimeout)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(lookupContext, "ip", host)
	if err != nil {
		if errors.Is(lookupContext.Err(), context.DeadlineExceeded) {
			return nil, errors.New("download host resolution timed out")
		}
		return nil, errors.New("download host could not be resolved")
	}
	if len(addresses) == 0 {
		return nil, errors.New("download host resolved to no addresses")
	}
	for _, address := range addresses {
		if !IsPublicAddress(address) {
			return nil, errors.New("download host resolves to a private or non-public address")
		}
	}
	return addresses, nil
}

// DownloadFromURL validates each hop and reads at most maximumBytes into
// memory. Redirects are handled explicitly so each target is revalidated.
func DownloadFromURL(ctx context.Context, raw string, maximumBytes uint64, effective proxy.EffectiveProxy) ([]byte, error) {
	current, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("provider returned an invalid download URL")
	}
	for redirectCount := 0; redirectCount <= maxDownloadRedirects; redirectCount++ {
		host, port, err := ValidateDownloadURLShape(current)
		if err != nil {
			return nil, err
		}
		addresses, err := ResolvePublicAddresses(ctx, host, port)
		if err != nil {
			return nil, err
		}
		client, err := downloadClient(host, port, addresses, downloadHopTimeout, effective)
		if err != nil {
			return nil, safeHTTPError(err, effective)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
		if err != nil {
			return nil, errors.New("provider returned an invalid download URL")
		}
		response, err := client.Do(request)
		if err != nil {
			client.CloseIdleConnections()
			return nil, safeHTTPError(err, effective)
		}
		if response.StatusCode >= 300 && response.StatusCode <= 399 {
			_ = response.Body.Close()
			client.CloseIdleConnections()
			if redirectCount == maxDownloadRedirects {
				return nil, errors.New("download exceeded the redirect limit")
			}
			location := response.Header.Get("Location")
			if location == "" {
				return nil, errors.New("download redirect did not include a valid location")
			}
			current, err = ValidateRedirectTarget(ctx, current, location)
			if err != nil {
				return nil, err
			}
			continue
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			_ = response.Body.Close()
			client.CloseIdleConnections()
			return nil, fmt.Errorf("download server returned HTTP %d", response.StatusCode)
		}
		if responseSizeExceeds(maximumBytes, response.ContentLength) {
			_ = response.Body.Close()
			client.CloseIdleConnections()
			return nil, errors.New("download exceeds configured size limit")
		}
		body, err := readLimited(response.Body, maximumBytes)
		_ = response.Body.Close()
		client.CloseIdleConnections()
		if err != nil {
			if errors.Is(err, errDownloadTooLarge) {
				return nil, errors.New("download exceeds configured size limit")
			}
			return nil, safeHTTPError(err, effective)
		}
		return body, nil
	}
	return nil, errors.New("download exceeded the redirect limit")
}

var errDownloadTooLarge = errors.New("download exceeds configured size limit")

func readLimited(reader io.Reader, maximumBytes uint64) ([]byte, error) {
	const chunkSize = 32 * 1024
	bytes := make([]byte, 0, minUint64(maximumBytes, chunkSize))
	buffer := make([]byte, chunkSize)
	for {
		count, err := reader.Read(buffer)
		if count > 0 {
			if !downloadChunkFits(maximumBytes, uint64(len(bytes)), uint64(count)) {
				return nil, errDownloadTooLarge
			}
			bytes = append(bytes, buffer[:count]...)
		}
		if err != nil {
			if err == io.EOF {
				return bytes, nil
			}
			return nil, err
		}
	}
}

func minUint64(value uint64, limit int) int {
	if value < uint64(limit) {
		return int(value)
	}
	return limit
}

func responseSizeExceeds(maximumBytes uint64, contentLength int64) bool {
	return contentLength >= 0 && uint64(contentLength) > maximumBytes
}

func downloadChunkFits(maximumBytes, currentBytes, chunkBytes uint64) bool {
	return currentBytes <= maximumBytes && chunkBytes <= maximumBytes-currentBytes
}

func downloadClient(host string, port uint16, addresses []netip.Addr, timeout time.Duration, effective proxy.EffectiveProxy) (*http.Client, error) {
	client, err := NewHTTPClient(timeout, effective)
	if err != nil {
		return nil, err
	}
	// This function's caller validates redirects hop by hop. Without this,
	// net/http follows a CDN redirect using this hop's pinned dialer, which
	// rejects the new host or port before the caller can validate it.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if effective.IsDirect() {
		transport := client.Transport.(*http.Transport)
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			requestedHost, requestedPort, err := net.SplitHostPort(address)
			if err != nil || !strings.EqualFold(strings.Trim(requestedHost, "[]"), host) || requestedPort != strconv.Itoa(int(port)) {
				return nil, errors.New("download target changed after validation")
			}
			dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
			var lastError error
			for _, resolved := range addresses {
				connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.String(), requestedPort))
				if err == nil {
					return connection, nil
				}
				lastError = err
			}
			if lastError == nil {
				lastError = errors.New("download host resolved to no addresses")
			}
			return nil, lastError
		}
	}
	return client, nil
}

// ValidateRedirectTarget resolves and validates a redirect before it can be
// requested. The next download loop validates the same target again before
// opening the connection, pinning direct requests to that fresh resolution.
func ValidateRedirectTarget(ctx context.Context, current *url.URL, location string) (*url.URL, error) {
	reference, err := url.Parse(location)
	if err != nil {
		return nil, errors.New("download redirect included an invalid location")
	}
	target := current.ResolveReference(reference)
	host, port, err := ValidateDownloadURLShape(target)
	if err != nil {
		return nil, err
	}
	if _, err := ResolvePublicAddresses(ctx, host, port); err != nil {
		return nil, err
	}
	return target, nil
}

func safeHTTPError(err error, effective proxy.EffectiveProxy) error {
	message := err.Error()
	var urlError *url.Error
	if errors.As(err, &urlError) && urlError.Err != nil {
		message = urlError.Err.Error()
	}
	message = effective.RedactText(message)
	runes := []rune(message)
	if len(runes) > 300 {
		message = string(runes[:300])
	}
	return errors.New(message)
}
