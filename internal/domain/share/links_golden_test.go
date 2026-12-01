package share

import (
	"regexp"
	"testing"

	"github.com/remisb/foundation/links"
)

// Share Links and order confirmation links already sent are looked up by this
// hash (shares.token_hash, order_confirmations.token_hash): a foundation
// upgrade must never change it, nor the tokens' format.
func TestLinkTokenFormatIsStable(t *testing.T) {
	if got := links.HashToken("fixed-token"); got != "648f312cf893d191028cba09f60f8ffe95624c9ef2d40a0c2f0db0e356e37e0f" {
		t.Errorf("HashToken = %s", got)
	}
	seen := map[string]bool{}
	for range 100 {
		tok, err := links.NewToken()
		if err != nil || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(tok) || seen[tok] {
			t.Fatalf("NewToken = %q, %v (seen before: %v)", tok, err, seen[tok])
		}
		seen[tok] = true
	}
}
