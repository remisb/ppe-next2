package document

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/vault"
)

// oldWrite inserts a document and its links as the code before A11-2b does:
// requires only, no labels.
func oldWrite(t *testing.T, pool *pgxpool.Pool, actor uuid.UUID, typ string, requires []string, links map[uuid.UUID][]string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO vault.documents (id, type, type_words, title, origin, sealed, requires,
		created_at, created_by_user_id, updated_at, updated_by_user_id)
		VALUES ($1, $2, '', 'Garantija', 'uploaded', false, $3, now(), $4, now(), $4)`, id, typ, requires, actor); err != nil {
		t.Fatal(err)
	}
	for subject, reqs := range links {
		if _, err := pool.Exec(ctx, `INSERT INTO vault.links (document_id, subject_kind, subject_id, label, requires, locked, created_at, created_by_user_id)
			VALUES ($1, 'asset', $2, 'SIM-000001', $3, false, now(), $4)`, id, subject, reqs, actor); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func storedLabels(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (doc, links []string) {
	t.Helper()
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `SELECT labels FROM vault.documents WHERE id = $1`, id).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT coalesce(array_agg(DISTINCT l ORDER BY l), '{}') FROM vault.links, unnest(labels) l WHERE document_id = $1`, id).Scan(&links); err != nil {
		t.Fatal(err)
	}
	return doc, links
}

// A document the code before A11-2b writes (the deploy's window, a rollback)
// gets its labels from requires, so it never reads as label-free, which every
// reader may see; a document with neither is refused.
func TestPostgresOldWritesAreLabelled(t *testing.T) {
	app, _, actor := newTestPool(t)
	ctx := context.Background()
	sim := uuid.New()
	id := oldWrite(t, app, actor, "asset.document", []string{"sim_cards.read", "vault.read"}, map[uuid.UUID][]string{sim: {"sim_cards.read"}})
	doc, links := storedLabels(t, app, id)
	if !slices.Equal(doc, []string{vault.LabelSIM, vault.LabelVault}) || !slices.Equal(links, []string{vault.LabelSIM}) {
		t.Fatalf("labels = %v, links %v", doc, links)
	}

	svc := NewService(NewPostgresRepository(app), stubSubjects{})
	listed := func(r Reader) bool {
		p, err := svc.Search(ctx, r, Query{})
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(p.Documents, func(h Hit) bool { return h.ID == id })
	}
	if listed(readerOf(actor, vault.PermRead)) {
		t.Error("a reader without asset.sim.read finds the SIM's document")
	}
	if !listed(readerOf(actor, vault.PermRead, "asset.sim.read")) {
		t.Error("a reader with asset.sim.read does not find it")
	}
	// Get: refused by the labels alone (a document needs no version to be read).
	if _, err := svc.Get(ctx, readerOf(actor, vault.PermRead), id); !errors.Is(err, ErrNotFound) {
		t.Errorf("a reader without asset.sim.read: %v, want ErrNotFound", err)
	}
	if _, err := svc.Get(ctx, readerOf(actor, vault.PermRead, "asset.sim.read"), id); err != nil {
		t.Errorf("a reader with asset.sim.read: %v", err)
	}

	// The old code changing requires (a link added) relabels the document.
	if _, err := app.Exec(ctx, `UPDATE vault.documents SET requires = '{equipment.read,vault.read}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if doc, _ := storedLabels(t, app, id); !slices.Equal(doc, []string{vault.LabelEquipment, vault.LabelVault}) {
		t.Errorf("after the old code's update: %v", doc)
	}

	// Neither labels nor requires: refused, never anyone's.
	if _, err := app.Exec(ctx, `INSERT INTO vault.documents (id, type, type_words, title, origin, sealed, created_at, created_by_user_id, updated_at, updated_by_user_id)
		VALUES ($1, 'other', '', 'Nothing', 'uploaded', false, now(), $2, now(), $2)`, uuid.New(), actor); err == nil {
		t.Error("a document with no labels and no requires was stored")
	}
}

// Since A11-5a the code writes labels alone: a document's and its links'
// requires stay empty. Migration 0075's down fills them from the labels, as
// the code before wrote them, so its strict CHECK holds again; its up relaxes
// the CHECK again. Both run twice.
func TestPostgresNewWritesLeaveRequiresEmpty(t *testing.T) {
	app, owner, actor := newTestPool(t)
	ctx := context.Background()
	ana := addEmployee(t, owner, actor, "Ana", "Žukauskaitė")
	laptop := uuid.New()
	subs := stubSubjects{ana: {Label: "Ana Žukauskaitė"}, laptop: {Label: "EQ-0001 Laptop", Labels: []string{vault.LabelEquipment}}}
	svc := NewService(NewPostgresRepository(app), subs, WithFiles(&memStore{files: map[string][]byte{}}))
	reader := readerOf(actor, vault.PermRead, vault.PermManage, "asset.equipment.read")
	upload := func() uuid.UUID {
		t.Helper()
		d, err := svc.Upload(ctx, reader, "asset.document",
			Details{Title: "Garantija", Links: []LinkRef{{vault.Asset, laptop}, {vault.Employee, ana}}}, Upload{FileName: "w.pdf", Data: pdf})
		if err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	requires := func(id uuid.UUID) (doc, link []string) {
		t.Helper()
		if err := app.QueryRow(ctx, `SELECT requires FROM vault.documents WHERE id = $1`, id).Scan(&doc); err != nil {
			t.Fatal(err)
		}
		if err := app.QueryRow(ctx, `SELECT requires FROM vault.links WHERE document_id = $1 AND subject_kind = 'asset'`, id).Scan(&link); err != nil {
			t.Fatal(err)
		}
		return doc, link
	}
	id := upload()
	if doc, link := requires(id); len(doc) != 0 || len(link) != 0 {
		t.Errorf("requires = %v, link %v; want none", doc, link)
	}
	up, err := os.ReadFile("../../db/migrations/0075_legacy_keys_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("../../db/migrations/0075_legacy_keys_gone.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := owner.Exec(ctx, string(down)); err != nil {
			t.Fatal(err)
		}
		if doc, link := requires(id); !slices.Equal(doc, []string{"equipment.read", "vault.read"}) || !slices.Equal(link, []string{"equipment.read"}) {
			t.Errorf("after down: requires = %v, link %v", doc, link)
		}
		if doc, link := storedLabels(t, app, id); !slices.Equal(doc, []string{vault.LabelEquipment, vault.LabelVault}) || !slices.Equal(link, []string{vault.LabelEquipment}) {
			t.Errorf("after down: labels = %v, link %v", doc, link)
		}
		if _, err := owner.Exec(ctx, string(up)); err != nil {
			t.Fatal(err)
		}
		id = upload() // accepted without requires again
	}
}

// Migration 0072 labels each set of requires the code has ever written, and
// runs down and up again.
func TestPostgresVaultLabelsMigration(t *testing.T) {
	app, owner, actor := newTestPool(t)
	ctx := context.Background()
	up, err := os.ReadFile("../../db/migrations/0072_vault_labels.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("../../db/migrations/0072_vault_labels.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	sets := []struct {
		typ      string
		requires []string
		want     []string
	}{
		{"other", []string{"vault.read"}, []string{vault.LabelVault}},
		{"asset.document", []string{"equipment.read", "vault.read"}, []string{vault.LabelEquipment, vault.LabelVault}},
		{"asset.document", []string{"sim_cards.read", "vault.read"}, []string{vault.LabelSIM, vault.LabelVault}},
		{"employment.contract", []string{"vault.employment.read"}, []string{vault.LabelEmployment}},
	}
	for range 2 {
		if _, err := owner.Exec(ctx, string(down)); err != nil {
			t.Fatal(err)
		}
		ids := make([]uuid.UUID, len(sets))
		for i, s := range sets {
			ids[i] = oldWrite(t, app, actor, s.typ, s.requires, nil)
		}
		if _, err := owner.Exec(ctx, string(up)); err != nil {
			t.Fatal(err)
		}
		for i, s := range sets {
			if doc, _ := storedLabels(t, app, ids[i]); !slices.Equal(doc, s.want) {
				t.Errorf("%v labelled %v, want %v", s.requires, doc, s.want)
			}
		}
	}
	// 0072's up made the CHECK strict again: 0075 relaxes it, as the database
	// the code runs on has it.
	relax, err := os.ReadFile("../../db/migrations/0075_legacy_keys_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(relax)); err != nil {
		t.Fatal(err)
	}
}

// A render's blob sealed by the code before A11-2b has no labels: completing
// it labels the document from its type and links.
func TestRenderBlobsBothWays(t *testing.T) {
	old := pendingDocument{Document: Document{Type: "employment.contract"}, Links: []Link{{Kind: vault.Employee, ID: uuid.New()}}}
	if err := relabel(&old); err != nil || !slices.Equal(old.Document.Labels, []string{vault.LabelEmployment}) {
		t.Errorf("relabel = %v, %v", old.Document.Labels, err)
	}
	if err := relabel(&pendingDocument{Document: Document{Type: "no.such"}}); err == nil {
		t.Error("a blob of no type completed")
	}
}
