package providers

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
)

func TestDirectClientIgnoresEnvironmentProxyAndDisablesCompression(t *testing.T) {
	proxyRequests := make(chan struct{}, 1)
	environmentProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyRequests <- struct{}{}
		http.Error(w, "unexpected proxy", http.StatusBadGateway)
	}))
	defer environmentProxy.Close()
	t.Setenv("HTTP_PROXY", environmentProxy.URL)
	t.Setenv("HTTPS_PROXY", environmentProxy.URL)
	t.Setenv("http_proxy", environmentProxy.URL)
	t.Setenv("https_proxy", environmentProxy.URL)

	acceptedEncoding := make(chan string, 1)
	plainBody := []byte("compressed bytes stay compressed")
	var encoded bytes.Buffer
	writer := gzip.NewWriter(&encoded)
	if _, err := writer.Write(plainBody); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acceptedEncoding <- r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(encoded.Bytes())
	}))
	defer server.Close()

	client, err := NewHTTPClient(2*time.Second, proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if encoding := <-acceptedEncoding; encoding != "" {
		t.Fatalf("request Accept-Encoding = %q", encoding)
	}
	if !bytes.Equal(body, encoded.Bytes()) {
		t.Fatalf("response body was transparently decoded: %q", body)
	}
	select {
	case <-proxyRequests:
		t.Fatal("direct request used the environment proxy")
	default:
	}
}

func TestHTTPProxyAddsBasicAuthentication(t *testing.T) {
	var proxyAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyAuthorization = r.Header.Get("Proxy-Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	parsed, err := proxy.ParseProxyURL("http://alice:secret@" + strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewHTTPClient(2*time.Second, proxy.Via(parsed))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Get("http://target.example/resource")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if proxyAuthorization != "Basic YWxpY2U6c2VjcmV0" {
		t.Fatalf("Proxy-Authorization = %q", proxyAuthorization)
	}
}

func TestSOCKS5ProxyUsesUsernameAndPasswordAuthentication(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	type observed struct {
		user, password, host string
		port                 uint16
	}
	result := make(chan observed, 1)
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
		greeting := make([]byte, 2)
		if _, err := io.ReadFull(reader, greeting); err != nil {
			serverErr <- err
			return
		}
		methods := make([]byte, int(greeting[1]))
		if _, err := io.ReadFull(reader, methods); err != nil {
			serverErr <- err
			return
		}
		if greeting[0] != 5 || !bytes.Contains(methods, []byte{2}) {
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		if _, err := connection.Write([]byte{5, 2}); err != nil {
			serverErr <- err
			return
		}
		authHeader := make([]byte, 2)
		if _, err := io.ReadFull(reader, authHeader); err != nil {
			serverErr <- err
			return
		}
		username := make([]byte, int(authHeader[1]))
		if _, err := io.ReadFull(reader, username); err != nil {
			serverErr <- err
			return
		}
		passwordLength := make([]byte, 1)
		if _, err := io.ReadFull(reader, passwordLength); err != nil {
			serverErr <- err
			return
		}
		password := make([]byte, int(passwordLength[0]))
		if _, err := io.ReadFull(reader, password); err != nil {
			serverErr <- err
			return
		}
		if _, err := connection.Write([]byte{1, 0}); err != nil {
			serverErr <- err
			return
		}
		requestHeader := make([]byte, 4)
		if _, err := io.ReadFull(reader, requestHeader); err != nil {
			serverErr <- err
			return
		}
		var host string
		switch requestHeader[3] {
		case 1:
			address := make([]byte, 4)
			if _, err := io.ReadFull(reader, address); err != nil {
				serverErr <- err
				return
			}
			host = net.IP(address).String()
		case 3:
			length := make([]byte, 1)
			if _, err := io.ReadFull(reader, length); err != nil {
				serverErr <- err
				return
			}
			address := make([]byte, int(length[0]))
			if _, err := io.ReadFull(reader, address); err != nil {
				serverErr <- err
				return
			}
			host = string(address)
		case 4:
			address := make([]byte, 16)
			if _, err := io.ReadFull(reader, address); err != nil {
				serverErr <- err
				return
			}
			host = net.IP(address).String()
		default:
			serverErr <- io.ErrUnexpectedEOF
			return
		}
		portBytes := make([]byte, 2)
		if _, err := io.ReadFull(reader, portBytes); err != nil {
			serverErr <- err
			return
		}
		result <- observed{string(username), string(password), host, uint16(portBytes[0])<<8 | uint16(portBytes[1])}
		_, _ = connection.Write([]byte{5, 5, 0, 1, 127, 0, 0, 1, 0, 0})
	}()

	parsed, err := proxy.ParseProxyURL("socks5://alice:secret@" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewHTTPClient(2*time.Second, proxy.Via(parsed))
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://target.example/resource", nil)
	if err != nil {
		t.Fatal(err)
	}
	if response, err := client.Do(request); err == nil {
		_ = response.Body.Close()
		t.Fatal("SOCKS5 proxy rejection unexpectedly succeeded")
	}
	select {
	case err := <-serverErr:
		t.Fatal(err)
	case got := <-result:
		if got.user != "alice" || got.password != "secret" || got.host != "target.example" || got.port != 80 {
			t.Fatalf("SOCKS5 request = %#v", got)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("SOCKS5 proxy did not receive authentication and CONNECT")
	}
}

func TestProviderRedirectAllowlistAndLimit(t *testing.T) {
	for _, test := range []struct {
		provider string
		target   string
		allowed  bool
	}{
		{"yandex", "https://cloud-api.yandex.net/v1/disk", true},
		{"yandex", "https://sub.cloud-api.yandex.net/v1/disk", false},
		{"yandex", "https://disk.yandex.ru/path", true},
		{"yandex", "https://cdn.storage.yandex.net/file", true},
		{"yandex", "https://notdisk.yandex.ru/path", false},
		{"yandex", "http://disk.yandex.ru/path", false},
		{"yandex", "https://disk.yandex.ru:444/path", false},
		{"mail", "https://api.cloud.mail.ru/v2", true},
		{"mail", "https://cdn.datacloudmail.ru/file", true},
		{"mail", "https://evil.example/file", false},
		{"unknown", "https://cloud.mail.ru/file", false},
	} {
		parsed, err := url.Parse(test.target)
		if err != nil {
			t.Fatal(err)
		}
		if got := providerRedirectAllowed(test.provider, parsed); got != test.allowed {
			t.Errorf("providerRedirectAllowed(%q, %q) = %t", test.provider, test.target, got)
		}
	}
	client, err := NewProviderHTTPClient("yandex", time.Second, proxy.Direct())
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodGet, "https://disk.yandex.ru/next", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.CheckRedirect(request, make([]*http.Request, 5)); err != nil {
		t.Fatalf("fifth redirect was stopped: %v", err)
	}
	if err := client.CheckRedirect(request, make([]*http.Request, 6)); err != http.ErrUseLastResponse {
		t.Fatalf("sixth redirect result = %v", err)
	}
}
