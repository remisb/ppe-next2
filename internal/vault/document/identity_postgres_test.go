package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/ppe-next2/internal/vault"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// Identity documents in the vault's tables (ADR 0010, migration 0085) are
// not the vault's: not listed, found or read, even by someone holding every
// permission, while their label is unregistered (until A16-4), and never its
// retention's or shredding's, removed ones included: their person is
// shredded as a whole by Personnel files.
func TestPostgresIdentityRowsAreNotTheVaults(t *testing.T) {
	app, owner, actor := newTestPool(t)
	ctx := context.Background()
	ana := addEmployee(t, owner, actor, "Ana", "Žukauskaitė")
	at := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	sum := sha256.Sum256([]byte("number|LTU|AB1"))
	doc := identity.Document{ID: uuid.New(), EmployeeID: ana, Kind: "passport", IssuingState: "LTU", ExpiresOn: "2030-01-01",
		FieldsSealed: bytes.Repeat([]byte{1}, 64), NumberIndex: sum[:], CreatedAt: at, CreatedByUserID: actor,
		Copies: []identity.Copy{{ID: uuid.New(), Side: "page", ObjectKey: "personnel/x/page", SHA256: sum[:], Bytes: 10}}}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		if err := identity.InsertPerson(ctx, tx, identity.Person{EmployeeID: ana, CreatedAt: at, UpdatedAt: at, UpdatedByUserID: actor},
			identity.Key{Sealed: bytes.Repeat([]byte{2}, 60), KeyID: 1}, nil); err != nil {
			return err
		}
		return identity.InsertDocument(ctx, tx, doc, "Ana Žukauskaitė")
	}); err != nil {
		t.Fatal(err)
	}
	store := &memStore{files: map[string][]byte{"personnel/x/page": {1}}}
	svc := NewService(NewPostgresRepository(app), stubSubjects{ana: {Label: "Ana Žukauskaitė"}}, WithFiles(store),
		WithEmployments(stubEmployments{ana: "2020-01-31"}), WithClock(func() time.Time { return at }))
	all := readerOf(actor, vault.PermRead, vault.PermManage, vault.PermEmploymentRead, vault.PermEmploymentManage, vault.PermPersonnelRead)

	if p, err := svc.Search(ctx, all, Query{Words: "pasas"}); err != nil || p.Total != 0 {
		t.Errorf("search by its type's words: %+v %v", p, err)
	}
	if p, err := svc.Search(ctx, all, Query{Subject: &LinkRef{vault.Employee, ana}}); err != nil || p.Total != 0 {
		t.Errorf("search by its employee: %+v %v", p, err)
	}
	if hits, err := svc.BySubject(ctx, all, LinkRef{vault.Employee, ana}); err != nil || len(hits) != 0 {
		t.Errorf("by subject: %+v %v", hits, err)
	}
	if _, err := svc.Get(ctx, all, doc.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: %v", err)
	}

	// Retention: not a candidate, removed or not, and no retain_until of its own.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, removed := range []bool{false, true} {
		if removed {
			if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error { return identity.Remove(ctx, tx, doc.ID, at, actor) }); err != nil {
				t.Fatal(err)
			}
		}
		cands, err := NewPostgresRepository(app).Retained(ctx, timedTypes())
		if err != nil || len(cands) != 0 {
			t.Errorf("removed %v: candidates %+v %v", removed, cands, err)
		}
		if res, err := svc.ShredDue(ctx, logger); err != nil || res.Documents != 0 || res.Failed != 0 {
			t.Errorf("removed %v: shred due %+v %v", removed, res, err)
		}
	}
	day := "2030-01-01"
	if err := NewPostgresRepository(app).SetRetainUntil(ctx, doc.ID, &day); err != nil {
		t.Fatal(err)
	}
	var retain *string
	if err := owner.QueryRow(ctx, `SELECT retain_until::text FROM vault.documents WHERE id = $1`, doc.ID).Scan(&retain); err != nil || retain != nil {
		t.Errorf("retain_until = %v %v", retain, err)
	}
	if len(store.files) != 1 {
		t.Error("its copy was deleted")
	}
}
