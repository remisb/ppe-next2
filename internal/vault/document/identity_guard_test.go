package document

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/vault"
)

// identityRow is an identity document (ADR 0010) as the vault would read it,
// labelled vault so the guards behind the label check are reached: the
// identity label itself is registered only in A16-4, and until then hides it
// from everyone before any of them.
func identityRow(f fixture) Document {
	d := Document{ID: uuid.New(), Type: vault.PassportType, Sealed: true, Labels: []string{vault.LabelVault},
		Versions: []Version{{ID: uuid.New(), Number: 1, Origin: VersionOriginal,
			File: File{ID: uuid.New(), ObjectKey: "personnel/x", FileName: "page.jpg", ContentType: "image/jpeg", SizeBytes: 1, Sealed: true}}}}
	f.repo.docs[d.ID] = d
	return d
}

// The vault never opens, holds or reads the text of an identity document:
// its person's key is Personnel files', its hold its person's, its copies
// never read for text.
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
	if _, err := f.svc.SetHold(ctx, all, d.ID, &until, "Byla"); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "identity document") {
		t.Errorf("SetHold = %v, want refused", err)
	}
	if err := f.svc.ReadText(ctx, d.Versions[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if text.got != nil || len(f.repo.texts) != 1 || f.repo.texts[0].State != TextSkipped {
		t.Errorf("ReadText read %d bytes, texts %+v; want none read, skipped", len(text.got), f.repo.texts)
	}
	// Nothing to change here: no one manages the type.
	if err := f.svc.Remove(ctx, all, d.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("Remove = %v, want forbidden", err)
	}
	if _, err := f.svc.AddVersion(ctx, all, d.ID, Upload{FileName: "p.jpg", Data: pdf}); !errors.Is(err, ErrForbidden) {
		t.Errorf("AddVersion = %v, want forbidden", err)
	}
	// With its own label, unregistered, it is no one's.
	d.Labels = []string{vault.LabelPersonnel}
	f.repo.docs[d.ID] = d
	if _, err := f.svc.Get(ctx, all, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get = %v, want not found", err)
	}
}
