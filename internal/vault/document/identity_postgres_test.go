package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/vault"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// Identity documents in the vault's tables (ADR 0010) are listed to holders
// of their label, Personnel files' read permission (A16-4), with their
// issuing state and never a number; those not on the Employee Record only
// with Personnel files' write too (D11). Other vault readers get the current
// ones' kind, state and expiry beside the employee instead. By subject
// (the employee page) lists none, and Get finds none for anyone. They are
// never the vault's retention's or shredding's, removed ones included:
// their person is shredded as a whole by Personnel files.
func TestPostgresIdentityRowsAreListedNotOpened(t *testing.T) {
	app, owner, actor := newTestPool(t)
	ctx := context.Background()
	ana := addEmployee(t, owner, actor, "Ana", "Žukauskaitė")
	at := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	identityDoc := func(kind, number string) identity.Document {
		sum := sha256.Sum256([]byte("number|LTU|" + number))
		return identity.Document{ID: uuid.New(), EmployeeID: ana, Kind: kind, IssuingState: "LTU", ExpiresOn: "2030-01-01",
			FieldsSealed: bytes.Repeat([]byte{1}, 64), NumberIndex: sum[:], CreatedAt: at, CreatedByUserID: actor,
			Copies: []identity.Copy{{ID: uuid.New(), Side: "page", ObjectKey: "personnel/x/" + number, SHA256: sum[:], Bytes: 10}}}
	}
	// A passport on the record, a newer one that superseded it (on the
	// record too), an ID card off it, and a removed residence permit.
	old, doc, card, gone := identityDoc("passport", "AB1"), identityDoc("passport", "AB2"), identityDoc("id_card", "C3"), identityDoc("residence_permit", "R4")
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		if err := identity.InsertPerson(ctx, tx, identity.Person{EmployeeID: ana, CreatedAt: at, UpdatedAt: at, UpdatedByUserID: actor},
			identity.Key{Sealed: bytes.Repeat([]byte{2}, 60), KeyID: 1}, nil); err != nil {
			return err
		}
		for _, d := range []identity.Document{old, doc, card, gone} {
			d.OnEmployeeRecord = d.Kind == "passport"
			if err := identity.InsertDocument(ctx, tx, d, "Ana Žukauskaitė"); err != nil {
				return err
			}
		}
		if err := identity.Supersede(ctx, tx, old.ID, at, actor); err != nil {
			return err
		}
		return identity.Remove(ctx, tx, gone.ID, at, actor)
	}); err != nil {
		t.Fatal(err)
	}
	store := &memStore{files: map[string][]byte{"personnel/x/AB2": {1}}}
	svc := NewService(NewPostgresRepository(app), stubSubjects{ana: {Label: "Ana Žukauskaitė"}}, WithFiles(store),
		WithEmployments(stubEmployments{ana: "2020-01-31"}), WithClock(func() time.Time { return at }),
		WithIdentityDocuments(NewPostgresRepository(app).IdentityDocuments()))
	cert, err := svc.Upload(ctx, readerOf(actor, vault.PermRead, vault.PermManage), "employee.certificate",
		certificate(LinkRef{vault.Employee, ana}), Upload{FileName: "c.pdf", Data: pdf})
	if err != nil {
		t.Fatal(err)
	}
	ids := func(hits []Hit) []uuid.UUID {
		out := make([]uuid.UUID, 0, len(hits))
		for _, h := range hits {
			out = append(out, h.ID)
		}
		slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return out
	}
	want := func(docs ...uuid.UUID) []uuid.UUID {
		slices.SortFunc(docs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return docs
	}
	subject := Query{Subject: &LinkRef{vault.Employee, ana}}
	personnel := readerOf(actor, vault.PermPersonnelRead, vault.PermPersonnelWrite)
	readOnly := readerOf(actor, vault.PermPersonnelRead)
	both := readerOf(actor, vault.PermRead, vault.PermManage, vault.PermEmploymentRead, vault.PermPersonnelRead, vault.PermPersonnelWrite)
	vaultOnly := readerOf(actor, vault.PermRead)

	for name, c := range map[string]struct {
		reader   Reader
		q        Query
		docs     []uuid.UUID
		identity int
	}{
		"Personnel files, by employee":   {personnel, subject, want(old.ID, doc.ID, card.ID), 0},
		"Personnel files, by type words": {personnel, Query{Words: "pasas"}, want(old.ID, doc.ID), 0},
		"Personnel files, by name":       {personnel, Query{Words: "zukauskaite"}, want(old.ID, doc.ID, card.ID), 0},
		"read only: on the record (D11)": {readOnly, subject, want(old.ID, doc.ID), 1},
		// Words that match nothing find near spellings of the holder's name: D11 there too (and no
		// box: the misspelt words name no one exactly).
		"read only, a near spelling":      {readOnly, Query{Words: "zukauskiate"}, want(old.ID, doc.ID), 0},
		"both, by employee":               {both, subject, want(old.ID, doc.ID, card.ID, cert.ID), 0},
		"the vault's reader, by employee": {vaultOnly, subject, want(cert.ID), 2},
	} {
		p, err := svc.Search(ctx, c.reader, c.q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := ids(p.Documents); !slices.Equal(got, c.docs) || p.Total != len(c.docs) || len(p.Identity) != c.identity {
			t.Errorf("%s: documents %v (total %d), identity %+v; want %v, %d identity", name, got, p.Total, p.Identity, c.docs, c.identity)
		}
		for _, h := range p.Documents {
			if h.ID == cert.ID {
				if h.Identity != nil {
					t.Errorf("%s: the certificate has identity %+v", name, h.Identity)
				}
				continue
			}
			if h.Identity == nil || h.Identity.IssuingState != "LTU" || h.Identity.Superseded != (h.ID == old.ID) ||
				h.Number != nil || h.Title != "" || len(h.Links) != 1 || h.Links[0].Label != "Ana Žukauskaitė" {
				t.Errorf("%s: hit %+v identity %+v", name, h, h.Identity)
			}
		}
	}
	if p, err := svc.Search(ctx, readOnly, Query{Words: "zukauskiate"}); err != nil || !p.Near {
		t.Errorf("a near spelling was not searched as one: %+v %v", p, err)
	}
	// A read-only Personnel reader gets beside the hits the current one they
	// do not list: the ID card off the record, kind, state and expiry.
	if p, err := svc.Search(ctx, readOnly, subject); err != nil || len(p.Identity) != 1 || p.Identity[0].ID != card.ID {
		t.Errorf("read only: identity %+v %v", p.Identity, err)
	}
	// The vault's own reader gets the current ones: the newer passport and
	// the ID card, kind, state and expiry.
	p, err := svc.Search(ctx, vaultOnly, subject)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[uuid.UUID]string{}
	for _, r := range p.Identity {
		if r.EmployeeID != ana || r.IssuingState != "LTU" || r.ExpiresOn != "2030-01-01" {
			t.Errorf("identity row %+v", r)
		}
		kinds[r.ID] = r.Kind
	}
	if len(kinds) != 2 || kinds[doc.ID] != "passport" || kinds[card.ID] != "id_card" {
		t.Errorf("identity rows %+v", p.Identity)
	}
	if hits, err := svc.BySubject(ctx, both, LinkRef{vault.Employee, ana}); err != nil || !slices.Equal(ids(hits), []uuid.UUID{cert.ID}) {
		t.Errorf("by subject: %v %v", ids(hits), err)
	}
	for _, r := range []Reader{both, personnel, vaultOnly} {
		if _, err := svc.Get(ctx, r, doc.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("get: %v", err)
		}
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
		if err != nil || slices.ContainsFunc(cands, func(c Candidate) bool { return c.ID != cert.ID }) {
			t.Errorf("removed %v: candidates %+v %v", removed, cands, err)
		}
		// The certificate is due (its employment ended in 2020); none of hers.
		if res, err := svc.ShredDue(ctx, logger); err != nil || res.Failed != 0 {
			t.Errorf("removed %v: shred due %+v %v", removed, res, err)
		}
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM vault.documents WHERE person_id = $1`, ana).Scan(&n); err != nil || n != 4 {
			t.Errorf("removed %v: %d identity documents left, %v", removed, n, err)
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
	if _, ok := store.files["personnel/x/AB2"]; !ok {
		t.Error("its copy was deleted")
	}
}

// A person's shredding and its record are one: when the event cannot be
// made, nothing is shredded; with it, the person goes and the event is kept.
func TestPostgresShredPersonKeepsItsRecord(t *testing.T) {
	app, owner, actor := newTestPool(t)
	ctx := context.Background()
	ana := addEmployee(t, owner, actor, "Ana", "Žukauskaitė")
	at := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	sum := sha256.Sum256([]byte("number|LTU|AB1"))
	doc := identity.Document{ID: uuid.New(), EmployeeID: ana, Kind: "passport", IssuingState: "LTU", ExpiresOn: "2030-01-01",
		FieldsSealed: bytes.Repeat([]byte{1}, 64), NumberIndex: sum[:], CreatedAt: at, CreatedByUserID: actor,
		Copies: []identity.Copy{{ID: uuid.New(), Side: "page", ObjectKey: "personnel/x/AB1", SHA256: sum[:], Bytes: 10}}}
	if err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		if err := identity.InsertPerson(ctx, tx, identity.Person{EmployeeID: ana, CreatedAt: at, UpdatedAt: at, UpdatedByUserID: actor},
			identity.Key{Sealed: bytes.Repeat([]byte{2}, 60), KeyID: 1}, nil); err != nil {
			return err
		}
		return identity.InsertDocument(ctx, tx, doc, "Ana Žukauskaitė")
	}); err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresRepository(app)
	people := func() int {
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM vault.people WHERE employee_id = $1`, ana).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, _, err := repo.ShredPerson(ctx, ana, "2030-01-01", func(int) ([]audit.Event, error) {
		return nil, errors.New("no event")
	}); err == nil || people() != 1 {
		t.Fatalf("without its event: %v, %d people left; want an error and the person kept", err, people())
	}
	keys, found, err := repo.ShredPerson(ctx, ana, "2030-01-01", func(documents int) ([]audit.Event, error) {
		ev, err := audit.New(uuid.New(), nil, identity.EventFileShredded, identity.EventEntity, ana, at, nil,
			map[string]any{"documents": documents, "retention_months": 36})
		return []audit.Event{ev}, err
	})
	if err != nil || !found || !slices.Equal(keys, []string{"personnel/x/AB1"}) || people() != 0 {
		t.Fatalf("with it: keys %v, found %v, %v, %d people", keys, found, err, people())
	}
	var events int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE entity_id = $1 AND event = $2`, ana, identity.EventFileShredded).Scan(&events); err != nil || events != 1 {
		t.Errorf("%d shredded events, %v", events, err)
	}
	if _, found, err := repo.ShredPerson(ctx, ana, "2030-01-01", nil); err != nil || found {
		t.Errorf("again: found %v, %v; want no one", found, err)
	}
}
