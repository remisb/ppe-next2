package document

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/vault"
)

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

// Migration 0076 (A11-5b) drops requires, the trigger that labelled a row
// written with it alone, and labels_of, keeping the labels-only CHECK; its
// down puts them back, requires filled from the labels as the code before
// A11-5a wrote it. Both run twice.
func TestPostgresRequiresGone(t *testing.T) {
	app, owner, actor := newTestPool(t)
	dbtest.OldRoleTables(t, owner, "../../db/migrations") // 0076 writes role_permissions
	ctx := context.Background()
	ana := addEmployee(t, owner, actor, "Ana", "Žukauskaitė")
	laptop := uuid.New()
	subs := stubSubjects{ana: {Label: "Ana Žukauskaitė"}, laptop: {Label: "EQ-0001 Laptop", Labels: []string{vault.LabelEquipment}}}
	svc := NewService(NewPostgresRepository(app), subs, WithFiles(&memStore{files: map[string][]byte{}}))
	d, err := svc.Upload(ctx, readerOf(actor, vault.PermRead, vault.PermManage, "asset.equipment.read"), "asset.document",
		Details{Title: "Garantija", Links: []LinkRef{{vault.Asset, laptop}, {vault.Employee, ana}}}, Upload{FileName: "w.pdf", Data: pdf})
	if err != nil {
		t.Fatal(err)
	}
	up, err := os.ReadFile("../../db/migrations/0076_requires_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("../../db/migrations/0076_requires_gone.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	gone := func() {
		t.Helper()
		for what, q := range map[string]string{
			"the requires columns": `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'vault' AND column_name = 'requires')`,
			"labels_from_requires or labels_of": `SELECT EXISTS (SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
				WHERE n.nspname = 'vault' AND p.proname IN ('labels_from_requires', 'labels_of'))`,
			"the labels triggers": `SELECT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname IN ('vault_documents_labels', 'vault_links_labels'))`,
		} {
			var there bool
			if err := owner.QueryRow(ctx, q).Scan(&there); err != nil {
				t.Fatal(err)
			}
			if there {
				t.Errorf("%s still there", what)
			}
		}
		// No labels: refused by the labels-only CHECK, never anyone's.
		_, err := app.Exec(ctx, `INSERT INTO vault.documents (id, type, type_words, title, origin, sealed, created_at, created_by_user_id, updated_at, updated_by_user_id)
			VALUES ($1, 'other', '', 'Nothing', 'uploaded', false, now(), $2, now(), $2)`, uuid.New(), actor)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "documents_labelled" {
			t.Errorf("a document with no labels: %v, want the documents_labelled CHECK", err)
		}
		if doc, link := storedLabels(t, app, d.ID); !slices.Equal(doc, []string{vault.LabelEquipment, vault.LabelVault}) || !slices.Equal(link, []string{vault.LabelEquipment}) {
			t.Errorf("labels = %v, link %v", doc, link)
		}
	}
	gone()
	for range 2 {
		if _, err := owner.Exec(ctx, string(down)); err != nil {
			t.Fatal(err)
		}
		var doc, link []string
		if err := owner.QueryRow(ctx, `SELECT requires FROM vault.documents WHERE id = $1`, d.ID).Scan(&doc); err != nil {
			t.Fatal(err)
		}
		if err := owner.QueryRow(ctx, `SELECT requires FROM vault.links WHERE document_id = $1 AND subject_kind = 'asset'`, d.ID).Scan(&link); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(doc, []string{"equipment.read", "vault.read"}) || !slices.Equal(link, []string{"equipment.read"}) {
			t.Errorf("after down: requires = %v, link %v", doc, link)
		}
		// The trigger is back: a row the code before A11-2b writes, requires
		// alone, gets its labels.
		old := uuid.New()
		if _, err := app.Exec(ctx, `INSERT INTO vault.documents (id, type, type_words, title, origin, sealed, requires,
			created_at, created_by_user_id, updated_at, updated_by_user_id)
			VALUES ($1, 'asset.document', '', 'Garantija', 'uploaded', false, '{sim_cards.read,vault.read}', now(), $2, now(), $2)`, old, actor); err != nil {
			t.Fatal(err)
		}
		if got, _ := storedLabels(t, app, old); !slices.Equal(got, []string{vault.LabelSIM, vault.LabelVault}) {
			t.Errorf("after down: a requires-only row labelled %v", got)
		}
		if _, err := owner.Exec(ctx, string(up)); err != nil {
			t.Fatal(err)
		}
		gone()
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
