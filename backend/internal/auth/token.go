package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const tokenLen = 32

// NewSessionToken generates a random session token. Returns the raw token
// (to be sent to the client as a cookie value) and its SHA-256 hash (to be
// stored in the database) — the raw token itself is never persisted.
func NewSessionToken() (rawToken string, tokenHash []byte, err error) {
	raw := make([]byte, tokenLen)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generating token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(raw)
	return rawToken, HashSessionToken(rawToken), nil
}

// HashSessionToken hashes a raw session token as presented in a cookie, for
// comparison against the stored token_hash.
func HashSessionToken(rawToken string) []byte {
	sum := sha256.Sum256([]byte(rawToken))
	return sum[:]
}
