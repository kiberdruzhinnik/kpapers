package auth

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"golang.org/x/crypto/argon2"
)

func TestRustPHCVectorsVerifyAndWrongPasswordsFail(t *testing.T) {
	var corpus struct {
		Hashes []struct {
			Password string `json:"password"`
			PHC      string `json:"phc"`
		} `json:"argon2_phc_hashes"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "baseline", "ground-truth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Hashes) < 3 {
		t.Fatalf("expected 3+ Rust PHC vectors, got %d", len(corpus.Hashes))
	}
	for _, tc := range corpus.Hashes {
		if !VerifyPassword(tc.Password, tc.PHC) {
			t.Errorf("Rust PHC failed for known password %q", tc.Password)
		}
		if VerifyPassword(tc.Password+"!", tc.PHC) {
			t.Errorf("Rust PHC accepted incorrect password for %q", tc.Password)
		}
	}
}

func TestCustomArgon2ParametersVerify(t *testing.T) {
	const memory, iterations, threads = uint32(8192), uint32(1), uint8(2)
	salt := []byte("custom-salt-1234")
	digest := argon2.IDKey([]byte("custom password"), salt, iterations, memory, threads, 32)
	phc := "$argon2id$v=19$m=8192,t=1,p=2$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(digest)
	parsed, err := ParsePasswordHash(phc)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.MemoryKiB != memory || parsed.Time != iterations || parsed.Threads != threads {
		t.Fatalf("parsed parameters = %d/%d/%d", parsed.MemoryKiB, parsed.Time, parsed.Threads)
	}
	if !VerifyPassword("custom password", phc) || VerifyPassword("wrong", phc) {
		t.Fatal("custom-parameter PHC verification mismatch")
	}
}

func TestHashPasswordUsesRustDefaultArgon2Parameters(t *testing.T) {
	phc, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParsePasswordHash(phc)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.MemoryKiB != DefaultArgon2MemoryKiB || parsed.Time != DefaultArgon2Time || parsed.Threads != DefaultArgon2Threads || len(parsed.Salt) != DefaultArgon2SaltBytes || len(parsed.Digest) != int(DefaultArgon2KeyBytes) {
		t.Fatalf("default PHC parameters = %#v", parsed)
	}
	if !VerifyPassword("correct horse", phc) || VerifyPassword("incorrect", phc) {
		t.Fatal("generated PHC did not verify as expected")
	}
}

func TestAuthConfigPreservesEnvironmentValidationErrors(t *testing.T) {
	makeConfig := func(values map[string]string) config.AppConfig {
		return config.FromLookup(func(name string) (string, bool) {
			value, ok := values[name]
			return value, ok
		})
	}
	if _, err := FromConfig(makeConfig(nil)); err == nil || err.Error() != "OPERATOR_PASSWORD_HASH must be an Argon2 PHC hash" {
		t.Fatalf("missing hash error = %v", err)
	}
	if _, err := FromConfig(makeConfig(map[string]string{"OPERATOR_PASSWORD_HASH": "hash"})); err == nil || err.Error() != "SESSION_SIGNING_KEY must be configured" {
		t.Fatalf("missing key error = %v", err)
	}
	if _, err := FromConfig(makeConfig(map[string]string{"OPERATOR_PASSWORD_HASH": "hash", "SESSION_SIGNING_KEY": "short"})); err == nil || err.Error() != "SESSION_SIGNING_KEY must be at least 32 bytes" {
		t.Fatalf("short key error = %v", err)
	}
	valid, err := FromConfig(makeConfig(map[string]string{
		"OPERATOR_PASSWORD_HASH": "hash",
		"SESSION_SIGNING_KEY":    strings.Repeat("k", 32),
		"COOKIE_SECURE":          "false",
	}))
	if err != nil || valid.username != config.DefaultOperatorUsername || valid.secureCookie {
		t.Fatalf("valid config = %#v, err=%v", valid, err)
	}
}

func TestRustSessionTokenVectorsVerifyAndRespectExpiry(t *testing.T) {
	var corpus struct {
		SigningKey string `json:"session_signing_key_base64"`
		Sessions   []struct {
			Cookie  string `json:"cookie"`
			Expires string `json:"expires"`
			Nonce   string `json:"nonce"`
		} `json:"signed_kpapers_session_cookies"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "baseline", "ground-truth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	key, err := base64.RawStdEncoding.DecodeString(corpus.SigningKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(corpus.Sessions) < 3 {
		t.Fatalf("expected 3+ Rust session vectors, got %d", len(corpus.Sessions))
	}
	for _, tc := range corpus.Sessions {
		if !ValidSessionCookie("other=value; "+tc.Cookie, key, 100) {
			t.Errorf("Rust session did not verify: %s", tc.Cookie)
		}
		if ValidSessionCookie(tc.Cookie, key, mustUint(t, tc.Expires)) {
			t.Errorf("session remained valid at expiry: %s", tc.Cookie)
		}
	}

	nonce, err := base64.RawURLEncoding.DecodeString(corpus.Sessions[0].Nonce)
	if err != nil {
		t.Fatal(err)
	}
	token := CreateSessionToken(key, mustUint(t, corpus.Sessions[0].Expires), nonce)
	if got := SessionCookieName + "=" + token; got != corpus.Sessions[0].Cookie {
		t.Fatalf("signed Rust-compatible token = %q, want %q", got, corpus.Sessions[0].Cookie)
	}
}

func TestSessionTamperAndMalformedTokensFail(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	token := CreateSessionToken(key, 500, []byte("nonce"))
	if !ValidSessionCookie("x=y; "+SessionCookieName+"="+token, key, 499) {
		t.Fatal("valid session was rejected")
	}
	if ValidSessionCookie(SessionCookieName+"=not-base64!", key, 1) || ValidSessionCookie("other=value", key, 1) {
		t.Fatal("malformed or missing session was accepted")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	decoded[len(decoded)-1] ^= 1
	tampered := base64.RawURLEncoding.EncodeToString(decoded)
	if ValidSessionCookie(SessionCookieName+"="+tampered, key, 1) {
		t.Fatal("tampered session signature was accepted")
	}
}

func TestLoginAndLogoutCookieHeadersMatchRust(t *testing.T) {
	const token = "abc123"
	if got, want := LoginCookie(token, true), "kpapers_session=abc123; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=43200; Secure"; got != want {
		t.Fatalf("secure login cookie = %q, want %q", got, want)
	}
	if got, want := LoginCookie(token, false), "kpapers_session=abc123; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=43200"; got != want {
		t.Fatalf("insecure login cookie = %q, want %q", got, want)
	}
	if got, want := LogoutCookie(), "kpapers_session=; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=0; Secure"; got != want {
		t.Fatalf("logout cookie = %q, want %q", got, want)
	}
}

func mustUint(t *testing.T, value string) uint64 {
	t.Helper()
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
