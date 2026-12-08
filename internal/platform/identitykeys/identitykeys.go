// Package identitykeys is the key ring PPE gives the foundation's identity
// module (A12-4b): its email index (purpose identity.email) is PPE's own
// email hash (security.Service.EmailHash, from API_AUTH_KEY), so the
// security log PPE copied into identity keeps naming emails as it did, and
// the per-email limit goes on counting the failures from before the move.
// Nothing is sealed yet: identity seals only the authenticator's secret
// (TOTP), which PPE takes up at A12-5; until then Seal and Open answer
// ErrNoSealing.
package identitykeys

import (
	"context"
	"errors"
	"fmt"

	"github.com/remisb/foundation/keys"
)

// Email is the purpose identity indexes a sign-in's email under.
const Email keys.Purpose = "identity.email"

// ErrNoSealing: PPE seals nothing for identity before A12-5.
var ErrNoSealing = errors.New("identitykeys: identity seals nothing in PPE before A12-5")

// Ring is identity's keys.Ring over PPE's email hash.
type Ring struct {
	// EmailHash is security.Service.EmailHash: an HMAC-SHA256 of the email,
	// trimmed and lower-cased (identity passes it so already).
	EmailHash func(email string) []byte
}

var _ keys.Ring = Ring{}

// Index is the email's hash for Email; any other purpose is an error.
func (r Ring) Index(purpose keys.Purpose, value []byte) ([]byte, error) {
	if purpose != Email || r.EmailHash == nil {
		return nil, fmt.Errorf("identitykeys: no index for %q", purpose)
	}
	return r.EmailHash(string(value)), nil
}

// Indexes is Index alone: the email hash has one key.
func (r Ring) Indexes(purpose keys.Purpose, value []byte) ([][]byte, error) {
	ix, err := r.Index(purpose, value)
	if err != nil {
		return nil, err
	}
	return [][]byte{ix}, nil
}

// Seal is ErrNoSealing.
func (Ring) Seal(context.Context, keys.Purpose, []byte, []byte) ([]byte, error) {
	return nil, ErrNoSealing
}

// Open is ErrNoSealing.
func (Ring) Open(context.Context, keys.Purpose, []byte, []byte) ([]byte, error) {
	return nil, ErrNoSealing
}
