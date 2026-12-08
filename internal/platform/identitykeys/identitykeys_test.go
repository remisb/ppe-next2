package identitykeys_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
	"github.com/remisb/ppe-next2/internal/sealbox"
	"github.com/remisb/ppe-next2/internal/security"
)

// identity's email index is PPE's email hash, whatever the case and spaces
// of what was typed, so the copied log and the per-email limit carry on.
func TestTheEmailIndexIsPPEsEmailHash(t *testing.T) {
	sec := security.NewService(nil, security.Config{Key: bytes.Repeat([]byte{7}, 32)})
	ring := identitykeys.Ring{EmailHash: sec.EmailHash}
	// identity lower-cases and trims the email before it asks.
	ix, err := ring.Index(identitykeys.Email, []byte("ann@313.lt"))
	if err != nil || !bytes.Equal(ix, sec.EmailHash("  Ann@313.LT ")) {
		t.Fatalf("Index = %x, %v", ix, err)
	}
	all, err := ring.Indexes(identitykeys.Email, []byte("ann@313.lt"))
	if err != nil || len(all) != 1 || !bytes.Equal(all[0], ix) {
		t.Errorf("Indexes = %x, %v", all, err)
	}
	if _, err := ring.Index("identity.other", []byte("x")); err == nil {
		t.Error("another purpose is indexed")
	}
	if _, err := ring.Index(identitykeys.Recovery, []byte("x")); err == nil {
		t.Error("a recovery code is indexed without a key")
	}
	if _, err := ring.Seal(context.Background(), identitykeys.TOTP, []byte("s"), nil); !errors.Is(err, identitykeys.ErrNoSealing) {
		t.Errorf("Seal = %v", err)
	}
	if _, err := ring.Open(context.Background(), identitykeys.TOTP, []byte("s"), nil); !errors.Is(err, identitykeys.ErrNoSealing) {
		t.Errorf("Open = %v", err)
	}
}

// The recovery index is an HMAC of the raw bytes under its own key: not the
// email hash, which would trim and lower-case them.
func TestTheRecoveryIndexIsKeyedAndExact(t *testing.T) {
	a := identitykeys.Ring{RecoveryKey: bytes.Repeat([]byte{1}, 32)}
	b := identitykeys.Ring{RecoveryKey: bytes.Repeat([]byte{2}, 32)}
	x, err := a.Index(identitykeys.Recovery, []byte("\xffAbc"))
	if err != nil || len(x) != 32 {
		t.Fatalf("Index = %x, %v", x, err)
	}
	y, _ := a.Index(identitykeys.Recovery, []byte("\xfeabc"))
	z, _ := b.Index(identitykeys.Recovery, []byte("\xffAbc"))
	if bytes.Equal(x, y) || bytes.Equal(x, z) {
		t.Error("the index is not exact, or not keyed")
	}
	all, err := a.Indexes(identitykeys.Recovery, []byte("\xffAbc"))
	if err != nil || len(all) != 1 || !bytes.Equal(all[0], x) {
		t.Errorf("Indexes = %x, %v", all, err)
	}
}

func keyring(t *testing.T, current int16, keys map[int16]byte) *sealbox.Keyring {
	t.Helper()
	m := map[int16][]byte{}
	for id, b := range keys {
		m[id] = bytes.Repeat([]byte{b}, sealbox.KeySize)
	}
	k, err := sealbox.NewKeyring(current, m)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// The authenticator's secret is sealed under API_MFA_KEY's current key, its
// id before it, for the user it is: it opens after the key changes, while
// the old key is among the previous ones, and not for another user.
func TestTheAuthenticatorsSecretIsSealedUnderTheMFAKey(t *testing.T) {
	ctx := context.Background()
	user, other := uuid.New(), uuid.New()
	old := identitykeys.Ring{TOTP: keyring(t, 1, map[int16]byte{1: 0xa1})}
	sealed, err := old.Seal(ctx, identitykeys.TOTP, []byte("secret"), user[:])
	if err != nil {
		t.Fatal(err)
	}
	if id, _, ok := identitykeys.Split(sealed); !ok || id != 1 {
		t.Fatalf("key id %d, %v", id, ok)
	}
	if got, err := old.Open(ctx, identitykeys.TOTP, sealed, user[:]); err != nil || string(got) != "secret" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if _, err := old.Open(ctx, identitykeys.TOTP, sealed, other[:]); !errors.Is(err, sealbox.ErrOpen) {
		t.Errorf("another user's opens: %v", err)
	}
	next := identitykeys.Ring{TOTP: keyring(t, 2, map[int16]byte{1: 0xa1, 2: 0xb2})}
	if got, err := next.Open(ctx, identitykeys.TOTP, sealed, user[:]); err != nil || string(got) != "secret" {
		t.Errorf("after the change, Open = %q, %v", got, err)
	}
	again, _ := next.Seal(ctx, identitykeys.TOTP, []byte("secret"), user[:])
	if id, _, _ := identitykeys.Split(again); id != 2 {
		t.Errorf("sealed under key %d", id)
	}
	gone := identitykeys.Ring{TOTP: keyring(t, 2, map[int16]byte{2: 0xb2})}
	if _, err := gone.Open(ctx, identitykeys.TOTP, sealed, user[:]); !errors.Is(err, sealbox.ErrOpen) {
		t.Errorf("without the old key, Open = %v", err)
	}
	if _, err := next.Open(ctx, identitykeys.TOTP, []byte{0, 1}, user[:]); !errors.Is(err, sealbox.ErrOpen) {
		t.Errorf("a short value: %v", err)
	}
	if _, err := next.Seal(ctx, identitykeys.Email, []byte("x"), nil); err == nil {
		t.Error("another purpose is sealed")
	}
}
