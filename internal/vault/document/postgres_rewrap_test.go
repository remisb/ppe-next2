package document

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/remisb/ppe-next2/internal/sealbox"
	"github.com/remisb/ppe-next2/internal/vault"
)

// api -rewrap vault, as ppe_app: a sealed document's data key is sealed again
// under the new master key, and the document opens with it alone.
func TestPostgresRewrapDocumentKeys(t *testing.T) {
	app, owner, actor := newTestPool(t)
	ctx := context.Background()
	ana := addEmployee(t, owner, actor, "Ana", "Žukauskaitė")
	old, fresh := bytes.Repeat([]byte{5}, sealbox.KeySize), bytes.Repeat([]byte{6}, sealbox.KeySize)
	first, _ := sealbox.NewKeyring(1, map[int16][]byte{1: old})
	store := &memStore{files: map[string][]byte{}}
	day := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	service := func(keys *sealbox.Keyring) *Service {
		return NewService(NewPostgresRepository(app), stubSubjects{ana: {Label: "Ana Žukauskaitė"}}, WithFiles(store), WithKeys(keys),
			WithEmployments(stubEmployments{}), WithClock(func() time.Time { return day }))
	}
	clerk := Reader{ID: actor, Perms: []string{vault.PermEmploymentRead, vault.PermEmploymentManage}}
	d, err := service(first).Upload(ctx, clerk, "employment.contract", Details{Title: "Darbo sutartis Nr. 7", Links: []LinkRef{{vault.Employee, ana}}},
		Upload{FileName: "sutartis.pdf", Data: pdf})
	if err != nil {
		t.Fatal(err)
	}

	next, _ := sealbox.NewKeyring(2, map[int16][]byte{1: old, 2: fresh})
	res, err := sealbox.Rewrap(ctx, next, NewPostgresRepository(app).DocumentKeys(), DocumentKeyContext)
	if err != nil || res.Resealed != 1 || res.Changed != 0 {
		t.Fatalf("rewrap = %+v, %v", res, err)
	}
	onlyNew, _ := sealbox.NewKeyring(2, map[int16][]byte{2: fresh})
	if _, data, err := service(onlyNew).OpenSealed(ctx, clerk, d.ID, 1); err != nil || !bytes.Equal(data, pdf) {
		t.Fatalf("the file with the new key alone: %v", err)
	}
}
