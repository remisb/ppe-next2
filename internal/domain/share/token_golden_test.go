package share

import (
	"regexp"
	"testing"
)

// Links already sent out are looked up by this hash, so it must never change:
// lowercase hex SHA-256 of the token's bytes. A token is 32 random bytes,
// base64url without padding (43 characters).
func TestTokenFormatIsStable(t *testing.T) {
	if got := HashToken("fixed-token"); got != "648f312cf893d191028cba09f60f8ffe95624c9ef2d40a0c2f0db0e356e37e0f" {
		t.Errorf("HashToken = %s", got)
	}
	tok, err := newToken()
	if err != nil || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(tok) {
		t.Errorf("newToken = %q, %v", tok, err)
	}
}
