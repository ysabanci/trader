package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// NewSessionToken returns 256 bits of randomness, URL-safe. The token goes to
// the browser; only its hash is stored, so a copy of the database — a backup,
// say — holds nothing that can be replayed as a session.
func NewSessionToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken is the stored form of a token. SHA-256 without a salt is right
// here: the input is 256 random bits, not something a person chose, so there
// is nothing for a slow hash or a salt to protect.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
