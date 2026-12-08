// Package identitykeys is the key ring PPE gives the foundation's identity
// module (A12-4b):
//
//   - its email index (purpose identity.email) is PPE's own email hash
//     (security.Service.EmailHash, from API_AUTH_KEY), so the security log
//     PPE copied into identity keeps naming emails as it did, and the
//     per-email limit goes on counting the failures from before the move;
//   - the authenticator's secret (identity.totp, A12-5b) is sealed under
//     API_MFA_KEY's keyring, with the key's id before what it sealed, since
//     identity keeps no key id beside it;
//   - the recovery codes' index (identity.recovery, A12-5b) is an
//     HMAC-SHA256 under a key of its own derived from API_AUTH_KEY, so they
//     outlive a change of API_MFA_KEY (and not one of API_AUTH_KEY).
package identitykeys

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/remisb/foundation/keys"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// The purposes identity asks for.
const (
	Email    keys.Purpose = "identity.email"
	TOTP     keys.Purpose = "identity.totp"
	Recovery keys.Purpose = "identity.recovery"
)

// ErrNoSealing: the ring was given no keyring to seal the authenticator's
// secret with.
var ErrNoSealing = errors.New("identitykeys: no API_MFA_KEY to seal the authenticator's secret with")

// Ring is identity's keys.Ring over PPE's keys.
type Ring struct {
	// EmailHash is security.Service.EmailHash: an HMAC-SHA256 of the email,
	// trimmed and lower-cased (identity passes it so already).
	EmailHash func(email string) []byte
	// RecoveryKey keys the recovery codes' index.
	RecoveryKey []byte
	// TOTP seals the authenticator's secret (API_MFA_KEY's keyring).
	TOTP *sealbox.Keyring
}

var _ keys.Ring = Ring{}

// Index is the email's hash for Email and the HMAC under RecoveryKey for
// Recovery; any other purpose is an error.
func (r Ring) Index(purpose keys.Purpose, value []byte) ([]byte, error) {
	switch {
	case purpose == Email && r.EmailHash != nil:
		return r.EmailHash(string(value)), nil
	case purpose == Recovery && len(r.RecoveryKey) > 0:
		// The raw bytes: identity passes the user's id, then the code.
		h := hmac.New(sha256.New, r.RecoveryKey)
		h.Write(value)
		return h.Sum(nil), nil
	}
	return nil, fmt.Errorf("identitykeys: no index for %q", purpose)
}

// Indexes is Index alone: each index has one key.
func (r Ring) Indexes(purpose keys.Purpose, value []byte) ([][]byte, error) {
	ix, err := r.Index(purpose, value)
	if err != nil {
		return nil, err
	}
	return [][]byte{ix}, nil
}

// Seal is plain sealed for TOTP under the keyring's current key, bound to
// aad (TOTPContext): the key's id in two bytes, big-endian, then what
// sealbox sealed. Any other purpose is an error.
func (r Ring) Seal(_ context.Context, purpose keys.Purpose, plain, aad []byte) ([]byte, error) {
	if err := r.sealing(purpose); err != nil {
		return nil, err
	}
	sealed, id, err := r.TOTP.Seal(plain, TOTPContext(aad))
	if err != nil {
		return nil, err
	}
	return Prefix(id, sealed), nil
}

// Open is what Seal sealed for the same aad, under any key of the keyring.
func (r Ring) Open(_ context.Context, purpose keys.Purpose, sealed, aad []byte) ([]byte, error) {
	if err := r.sealing(purpose); err != nil {
		return nil, err
	}
	id, inner, ok := Split(sealed)
	if !ok {
		return nil, sealbox.ErrOpen
	}
	return r.TOTP.Open(inner, id, TOTPContext(aad))
}

func (r Ring) sealing(purpose keys.Purpose) error {
	if purpose != TOTP {
		return fmt.Errorf("identitykeys: nothing is sealed for %q", purpose)
	}
	if r.TOTP == nil {
		return ErrNoSealing
	}
	return nil
}

// TOTPContext is what the authenticator's secret is sealed for: the purpose
// and identity's aad (the user's id, as bytes).
func TOTPContext(aad []byte) []byte {
	return append([]byte(string(TOTP)+"\x00"), aad...)
}

// Prefix is sealed with key id's two bytes before it, as Seal stores it.
func Prefix(id int16, sealed []byte) []byte {
	out := make([]byte, 2, 2+len(sealed))
	binary.BigEndian.PutUint16(out, uint16(id)) //nolint:gosec // key ids are from 1
	return append(out, sealed...)
}

// Split is Prefix undone: the key's id and what sealbox sealed; false when
// stored is too short.
func Split(stored []byte) (int16, []byte, bool) {
	if len(stored) < 3 {
		return 0, nil, false
	}
	return int16(binary.BigEndian.Uint16(stored)), stored[2:], true //nolint:gosec // written by Prefix
}
