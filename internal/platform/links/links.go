// Package links makes the tokens of public links (an order's confirmation
// link, a Share Link) and the hash that is stored in their place. A token is
// shown once and never stored; a link is found again by HashToken. Each
// domain keeps its own table, routes and answers (404 or 410) for a token it
// does not know.
//
// The format is part of stored data: links already sent out are looked up by
// HashToken, so its output must never change.
package links

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// NewToken returns a link token: 32 random bytes, base64url without padding
// (43 characters).
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken is what is stored for token: the lowercase hex SHA-256 of its bytes.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
