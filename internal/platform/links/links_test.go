package links

import (
	"regexp"
	"testing"
)

// The values the domains stored before this package existed
// (order_confirmations.token_hash, shares.token_hash): links already sent out
// are looked up by them.
func TestFormatIsStable(t *testing.T) {
	if got := HashToken("fixed-token"); got != "648f312cf893d191028cba09f60f8ffe95624c9ef2d40a0c2f0db0e356e37e0f" {
		t.Errorf("HashToken = %s", got)
	}
	seen := map[string]bool{}
	for range 100 {
		tok, err := NewToken()
		if err != nil || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(tok) || seen[tok] {
			t.Fatalf("NewToken = %q, %v (seen before: %v)", tok, err, seen[tok])
		}
		seen[tok] = true
	}
}
