package aiusage

import (
	"bytes"
	"context"
	"testing"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// api -rewrap secrets, as ppe_app: the OpenAI key is sealed again under the
// new key and reads with it alone; with no key saved there is nothing to do.
func TestPostgresRewrapSecretKey(t *testing.T) {
	store, _, user := pgStore(t)
	ctx := context.Background()
	old, fresh := bytes.Repeat([]byte{5}, sealbox.KeySize), bytes.Repeat([]byte{6}, sealbox.KeySize)
	next, _ := sealbox.NewKeyring(2, map[int16][]byte{1: old, 2: fresh})
	if res, err := sealbox.Rewrap(ctx, next, store.SecretKeys(), SecretKeyContext); err != nil || res.Resealed != 0 {
		t.Fatalf("no key saved: %+v, %v", res, err)
	}
	if _, err := NewSettingsService(store, keyring(t)).SetKey(ctx, "sk-proj-0123456789abcdefWXYZ", user); err != nil {
		t.Fatal(err)
	}
	res, err := sealbox.Rewrap(ctx, next, store.SecretKeys(), SecretKeyContext)
	if err != nil || res.Resealed != 1 {
		t.Fatalf("rewrap = %+v, %v", res, err)
	}
	onlyNew, _ := sealbox.NewKeyring(2, map[int16][]byte{2: fresh})
	if key, err := NewSettingsService(store, onlyNew).Key(ctx); err != nil || key != "sk-proj-0123456789abcdefWXYZ" {
		t.Errorf("key with the new key alone = %q, %v", key, err)
	}
	if again, err := sealbox.Rewrap(ctx, next, store.SecretKeys(), SecretKeyContext); err != nil || again.Resealed != 0 {
		t.Errorf("second run = %+v, %v", again, err)
	}
}
