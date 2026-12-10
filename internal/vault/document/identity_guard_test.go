package document

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/vault"
)

// identityRow is an identity document (ADR 0010) as the vault reads it.
func identityRow(f fixture) Document {
	d := Document{ID: uuid.New(), Type: vault.PassportType, Sealed: true, Labels: []string{vault.LabelPersonnel},
		Versions: []Version{{ID: uuid.New(), Number: 1, Origin: VersionOriginal,
			File: File{ID: uuid.New(), ObjectKey: "personnel/x", FileName: "page.jpg", ContentType: "image/jpeg", SizeBytes: 1, Sealed: true}}}}
	f.repo.docs[d.ID] = d
	return d
}

// The vault lists an identity document but never opens, holds, changes or
// reads the text of one: its person's key is Personnel files', its hold its
// person's, its copies never read for text. Every path behind Get finds
// none; OpenSealed and SetHold refuse it by name too (a refusal that only Get
// hides).
func TestIdentityDocumentsAreNotTheVaults(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	text := &stubText{}
	f.svc.text = text
	d := identityRow(f)
	all := readerOf(uuid.New(), vault.PermRead, vault.PermManage, vault.PermPersonnelRead)

	if _, _, err := f.svc.OpenSealed(ctx, all, d.ID, 1); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "identity document") {
		t.Errorf("OpenSealed = %v, want refused", err)
	}
	until := "2030-01-01"
	if _, err := f.svc.SetHold(ctx, all, d.ID, &until, "Byla"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetHold = %v, want not found", err)
	}
	if err := f.svc.ReadText(ctx, d.Versions[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if text.got != nil || len(f.repo.texts) != 1 || f.repo.texts[0].State != TextSkipped {
		t.Errorf("ReadText read %d bytes, texts %+v; want none read, skipped", len(text.got), f.repo.texts)
	}
	if err := f.svc.Remove(ctx, all, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Remove = %v, want not found", err)
	}
	if _, err := f.svc.AddVersion(ctx, all, d.ID, Upload{FileName: "p.jpg", Data: pdf}); !errors.Is(err, ErrNotFound) {
		t.Errorf("AddVersion = %v, want not found", err)
	}
	if _, err := f.svc.Update(ctx, all, d.ID, Details{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update = %v, want not found", err)
	}
	// Listed in the vault, opened only on the employee page: Get finds it for
	// no one, and without the label nothing else reaches it either.
	if _, err := f.svc.Get(ctx, all, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get = %v, want not found", err)
	}
	vaultOnly := readerOf(uuid.New(), vault.PermRead, vault.PermManage)
	if _, _, err := f.svc.OpenSealed(ctx, vaultOnly, d.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("OpenSealed without the label = %v, want not found", err)
	}
}
