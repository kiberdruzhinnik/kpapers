package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
)

const (
	SessionCookieName = "kpapers_session"
	SessionSeconds    = uint64(43_200)
	LogoutCookieValue = "kpapers_session=; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=0; Secure"
)

// CreateSessionToken signs the exact Rust-compatible expiry:nonce payload and
// encodes payload plus a 32-byte HMAC-SHA256 signature as raw URL-safe base64.
func CreateSessionToken(signingKey []byte, expiry uint64, nonce []byte) string {
	payload := strconv.FormatUint(expiry, 10) + ":" + base64.RawURLEncoding.EncodeToString(nonce)
	mac := hmac.New(sha256.New, signingKey)
	_, _ = mac.Write([]byte(payload))
	encoded := make([]byte, 0, len(payload)+sha256.Size)
	encoded = append(encoded, payload...)
	encoded = append(encoded, mac.Sum(nil)...)
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func LoginCookie(token string, secure bool) string {
	cookie := SessionCookieName + "=" + token + "; Path=/api/management; HttpOnly; SameSite=Strict; Max-Age=43200"
	if secure {
		cookie += "; Secure"
	}
	return cookie
}

func LogoutCookie() string { return LogoutCookieValue }

// ValidSessionCookie validates the kpapers_session cookie inside a Cookie
// header using the Rust token format and an expiry strictly after now.
func ValidSessionCookie(cookieHeader string, signingKey []byte, now uint64) bool {
	prefix := SessionCookieName + "="
	var token string
	found := false
	for _, item := range strings.Split(cookieHeader, ";") {
		item = strings.TrimSpace(item)
		if strings.HasPrefix(item, prefix) {
			token = strings.TrimPrefix(item, prefix)
			found = true
			break
		}
	}
	if !found {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) < 33 {
		return false
	}
	payload := decoded[:len(decoded)-sha256.Size]
	signature := decoded[len(decoded)-sha256.Size:]
	mac := hmac.New(sha256.New, signingKey)
	_, _ = mac.Write(payload)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return false
	}
	expiryText, _, _ := strings.Cut(string(payload), ":")
	expiry, err := strconv.ParseUint(expiryText, 10, 64)
	return err == nil && expiry > now
}
