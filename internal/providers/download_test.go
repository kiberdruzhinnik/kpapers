package providers

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

func TestPublicAddressPolicy(t *testing.T) {
	for _, value := range []string{
		"0.0.0.0", "10.0.0.1", "100.64.0.1", "127.0.0.1", "169.254.1.2",
		"172.16.0.1", "192.0.0.1", "192.0.2.1", "192.88.99.1", "192.168.1.1",
		"198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1",
		"::", "::1", "fc00::1", "fe80::1", "ff02::1", "2001:db8::1", "2002::1",
		"::ffff:192.168.1.1",
	} {
		address := netip.MustParseAddr(value)
		if IsPublicAddress(address) {
			t.Errorf("accepted non-public address %s", value)
		}
	}
	for _, value := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		if !IsPublicAddress(netip.MustParseAddr(value)) {
			t.Errorf("rejected public address %s", value)
		}
	}
}

func TestDownloadURLShapeRequiresHTTPSAndRejectsCredentials(t *testing.T) {
	for _, test := range []struct{ raw, want string }{
		{"http://8.8.8.8/file", "download URL must use HTTPS"},
		{"https://user:secret@8.8.8.8/file", "download URL must not contain credentials"},
		{"https:///file", "download URL has no host"},
	} {
		parsed, err := url.Parse(test.raw)
		if err != nil {
			if test.want != "download URL has no host" {
				t.Fatalf("parse %q: %v", test.raw, err)
			}
			parsed = &url.URL{Scheme: "https", Path: "/file"}
		}
		if _, _, err := ValidateDownloadURLShape(parsed); err == nil || err.Error() != test.want {
			t.Errorf("ValidateDownloadURLShape(%q) error = %v, want %q", test.raw, err, test.want)
		}
	}
	parsed, err := url.Parse("https://cdn.example.org:8443/a.pdf")
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := ValidateDownloadURLShape(parsed)
	if err != nil || host != "cdn.example.org" || port != 8443 {
		t.Fatalf("shape = %q:%d, err=%v", host, port, err)
	}
}

func TestDownloadFromURLRejectsInvalidProtocolCredentialsAndPrivateLiteral(t *testing.T) {
	for _, test := range []struct{ raw, want string }{
		{"http://8.8.8.8/file", "download URL must use HTTPS"},
		{"https://127.0.0.1/file", "download host resolves to a private or non-public address"},
		{"https://user:secret@8.8.8.8/file", "download URL must not contain credentials"},
	} {
		_, err := DownloadFromURL(context.Background(), test.raw, 1024, proxy.Direct())
		if err == nil || err.Error() != test.want {
			t.Errorf("DownloadFromURL(%q) error = %v, want %q", test.raw, err, test.want)
		}
	}
}

func TestDownloadLimitsUseOverflowSafeChunkMath(t *testing.T) {
	if responseSizeExceeds(10, -1) || responseSizeExceeds(10, 10) || !responseSizeExceeds(10, 11) {
		t.Fatal("Content-Length boundary check is incorrect")
	}
	if !downloadChunkFits(10, 5, 5) || downloadChunkFits(10, 5, 6) || downloadChunkFits(^uint64(0), ^uint64(0), 1) {
		t.Fatal("stream chunk boundary check is incorrect")
	}
}

func TestRedirectValidationRejectsNonHTTPSAndPrivateTarget(t *testing.T) {
	current, err := url.Parse("https://downloads.example.org/file.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateRedirectTarget(context.Background(), current, "http://downloads.example.org/file.pdf"); err == nil || err.Error() != "download URL must use HTTPS" {
		t.Fatalf("non-HTTPS redirect error = %v", err)
	}
	if _, err := ValidateRedirectTarget(context.Background(), current, "https://127.0.0.1/private"); err == nil || err.Error() != "download host resolves to a private or non-public address" {
		t.Fatalf("private redirect error = %v", err)
	}
}

func TestProxiedDownloadConnectsOnlyAfterPublicValidationAndRedactsError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	request := make(chan string, 1)
	serverErr := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer connection.Close()
		_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
		reader := bufio.NewReader(connection)
		var bytes strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				serverErr <- err
				return
			}
			bytes.WriteString(line)
			if line == "\r\n" {
				break
			}
			if bytes.Len() > 8192 {
				serverErr <- errors.New("proxy request header too large")
				return
			}
		}
		request <- bytes.String()
		_, _ = connection.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
	}()
	parsed, err := proxy.ParseProxyURL("http://alice:secret@" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_, err = DownloadFromURL(context.Background(), "https://8.8.8.8/file.pdf", 1024, proxy.Via(parsed))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("proxy error = %v", err)
	}
	select {
	case err := <-serverErr:
		t.Fatal(err)
	case got := <-request:
		if !strings.HasPrefix(got, "CONNECT 8.8.8.8:443 ") {
			t.Fatalf("proxy request = %q", got)
		}
		if !strings.Contains(strings.ToLower(got), "proxy-authorization:") {
			t.Fatalf("proxy auth header missing: %q", got)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("proxy did not receive CONNECT")
	}
	_, err = DownloadFromURL(context.Background(), "https://127.0.0.1/private.pdf", 1024, proxy.Via(parsed))
	if err == nil || err.Error() != "download host resolves to a private or non-public address" {
		t.Fatalf("private proxied URL error = %v", err)
	}
}

func TestDirectDownloadClientPinsSuppliedResolution(t *testing.T) {
	client, err := downloadClient("controlled-resolution.test", 443, []netip.Addr{netip.MustParseAddr("8.8.8.8")}, time.Second, proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.DialContext == nil {
		t.Fatal("direct download transport has no pinned DialContext")
	}
}

func TestDownloadClientReturnsRedirectBeforeFollowingNewTarget(t *testing.T) {
	targetRequests := make(chan struct{}, 1)
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		targetRequests <- struct{}{}
		writer.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", target.URL)
		writer.WriteHeader(http.StatusFound)
	}))
	defer origin.Close()

	parsed, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.ParseUint(parsed.Port(), 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	address := netip.MustParseAddr(parsed.Hostname())
	client, err := downloadClient(parsed.Hostname(), uint16(port), []netip.Addr{address}, time.Second, proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}

	response, err := client.Get(origin.URL)
	if err != nil {
		t.Fatalf("download client followed the redirect before validation: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusFound || response.Header.Get("Location") != target.URL {
		t.Fatalf("response = %d Location %q, want redirect to %q", response.StatusCode, response.Header.Get("Location"), target.URL)
	}
	select {
	case <-targetRequests:
		t.Fatal("redirect destination was contacted before the caller validated it")
	default:
	}
}
