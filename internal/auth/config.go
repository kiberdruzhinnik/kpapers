package auth

import (
	"errors"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

var (
	errorsPasswordHashMissing = errors.New("OPERATOR_PASSWORD_HASH must be an Argon2 PHC hash")
	errorsSigningKeyMissing   = errors.New("SESSION_SIGNING_KEY must be configured")
	errorsSigningKeyTooShort  = errors.New("SESSION_SIGNING_KEY must be at least 32 bytes")
)

type AuthConfig struct {
	username     string
	passwordHash string
	signingKey   []byte
	secureCookie bool
}

func FromConfig(config config.AppConfig) (AuthConfig, error) {
	passwordHash, ok := config.OperatorPasswordHash.AsString()
	if !ok {
		return AuthConfig{}, errorsPasswordHashMissing
	}
	signingKey, ok := config.SessionSigningKey.AsString()
	if !ok {
		return AuthConfig{}, errorsSigningKeyMissing
	}
	if len(signingKey) < 32 {
		return AuthConfig{}, errorsSigningKeyTooShort
	}
	return AuthConfig{
		username:     config.OperatorUsername,
		passwordHash: passwordHash,
		signingKey:   []byte(signingKey),
		secureCookie: config.CookieSecure,
	}, nil
}

func (a AuthConfig) UsernameMatches(value string) bool { return value == a.username }

func (a AuthConfig) VerifyPassword(password string) bool {
	return VerifyPassword(password, a.passwordHash)
}

func (a AuthConfig) SecureCookie() bool { return a.secureCookie }

func (a AuthConfig) CreateSessionToken(expiry uint64, nonce []byte) string {
	return CreateSessionToken(a.signingKey, expiry, nonce)
}

func (a AuthConfig) ValidSessionCookie(cookieHeader string, now uint64) bool {
	return ValidSessionCookie(cookieHeader, a.signingKey, now)
}

func (a AuthConfig) LoginCookie(token string) string { return LoginCookie(token, a.secureCookie) }
