package identitykeys_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/remisb/ppe-next2/internal/platform/identitykeys"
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
	if _, err := ring.Index("identity.recovery", []byte("x")); err == nil {
		t.Error("another purpose is indexed")
	}
	if _, err := ring.Seal(context.Background(), "identity.totp", []byte("s"), nil); !errors.Is(err, identitykeys.ErrNoSealing) {
		t.Errorf("Seal = %v", err)
	}
	if _, err := ring.Open(context.Background(), "identity.totp", []byte("s"), nil); !errors.Is(err, identitykeys.ErrNoSealing) {
		t.Errorf("Open = %v", err)
	}
}
