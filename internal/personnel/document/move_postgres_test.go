package document

import (
	"bytes"
	"context"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db"
)

// The rows of the identity documents, each as JSON (bytea as hex), in order:
// what migration 0086 moves, in the vault and in personnel.*. The links' and
// indexes' created_at are left out of the vault's: personnel.* has no column
// for them, so a round trip gives them their document's or person's.
var (
	vaultRows = []string{
		`SELECT p.* FROM vault.people p`,
		`SELECT k.* FROM vault.person_keys k`,
		`SELECT b.purpose, b.digest, b.employee_id, b.document_id, b.live FROM vault.blind_indexes b`,
		`SELECT d.* FROM vault.documents d WHERE d.person_id IS NOT NULL`,
		`SELECT i.* FROM vault.identity_details i`,
		`SELECT v.* FROM vault.versions v JOIN vault.documents d ON d.id = v.document_id WHERE d.person_id IS NOT NULL`,
		`SELECT f.* FROM vault.files f JOIN vault.versions v ON v.id = f.version_id JOIN vault.documents d ON d.id = v.document_id
			WHERE d.person_id IS NOT NULL`,
		`SELECT t.* FROM vault.version_text t JOIN vault.versions v ON v.id = t.version_id JOIN vault.documents d ON d.id = v.document_id
			WHERE d.person_id IS NOT NULL`,
		`SELECT l.document_id, l.subject_kind, l.subject_id, l.employee_id, l.label, l.locked, l.created_by_user_id, l.labels
			FROM vault.links l JOIN vault.documents d ON d.id = l.document_id WHERE d.person_id IS NOT NULL`,
		`SELECT s.* FROM personnel.scans s`,
	}
	personnelRows = []string{
		`SELECT s.* FROM personnel.subjects s`,
		`SELECT k.* FROM personnel.subject_keys k`,
		`SELECT d.* FROM personnel.identity_documents d`,
		`SELECT c.* FROM personnel.document_copies c`,
		`SELECT s.* FROM personnel.scans s`,
	}
)

func snapshot(t *testing.T, pool *pgxpool.Pool, queries []string) [][]string {
	t.Helper()
	out := make([][]string, len(queries))
	for i, q := range queries {
		rows, err := pool.Query(context.Background(), `SELECT to_jsonb(x)::text FROM (`+q+`) x ORDER BY 1`)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out[i] = append(out[i], s)
		}
		rows.Close()
	}
	return out
}

func sameRows(t *testing.T, what string, queries []string, got, want [][]string) {
	t.Helper()
	for i := range queries {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("%s: %s\n got %v\nwant %v", what, queries[i], got[i], want[i])
		}
	}
}

// TestPostgresIdentityMove: migration 0086 moves Personnel files' identity
// documents into the vault's tables and back, losing nothing. The documents
// are saved through the service (into the vault), 0086's down moves them into
// personnel.* as the release before kept them, and its up moves them back:
// every row the same, byte for byte, as identity.InsertDocument wrote it, so
// the migration's SQL and the code agree (the types' words, the hash, the
// file names, the link, the search). Then the moved documents open with
// their keys, change, and are shredded through the code, with a round trip
// after each; a kept scan saved as one stays linked until it is shredded.
func TestPostgresIdentityMove(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()
	file := func(name string) string {
		t.Helper()
		b, err := os.ReadFile("../../db/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	up, down := file("0086_vault_identity_move.up.sql"), file("0086_vault_identity_move.down.sql")
	moved := func() bool {
		var to string
		if err := owner.QueryRow(ctx, `SELECT confrelid::regclass::text FROM pg_constraint WHERE conname = 'scans_document_id_fkey'`).Scan(&to); err != nil {
			t.Fatal(err)
		}
		return to == "vault.documents"
	}
	// Whatever happens, the package's other tests find 0086 and the grants.
	t.Cleanup(func() {
		if !moved() {
			_, _ = owner.Exec(context.Background(), up)
		}
		_, _ = owner.Exec(context.Background(), db.Grants())
	})
	// A migration in a transaction, as deploy/migrate.sh runs one.
	exec := func(sql string) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql)
			return err
		}); err != nil {
			t.Fatalf("%.60s: %v", sql, err)
		}
	}

	// Jonas: a passport saved from a kept scan, superseded by a newer one,
	// and an ID card with both sides; his employment ended, and he is held.
	scan := keptScan(t, owner, actor)
	first := passportParams(t, jonas, uuid.Nil)
	first.ScanID = scan
	j1, err := svc.Save(ctx, first, actor)
	if err != nil {
		t.Fatal(err)
	}
	renewed := jonas
	renewed.number, renewed.expiry = "91234568", "360515"
	j2, err := svc.Save(ctx, passportParams(t, renewed, j1.EmployeeID), actor)
	if err != nil {
		t.Fatal(err)
	}
	card := jonas
	card.number = "AB1234567"
	front := jpegBytes(t, 30, 20)
	cardParams := SaveParams{EmployeeID: j1.EmployeeID, MRZ: td1(card), Kind: IDCard, Surname: "Pavyzdys", GivenNames: "Jonas",
		Copies: map[Side][]byte{SideFront: front, SideBack: jpegBytes(t, 30, 21)}}
	j3, err := svc.Save(ctx, cardParams, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEmploymentEnded(ctx, j1.EmployeeID, ptr("2022-01-31"), actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHold(ctx, j1.EmployeeID, ptr("2027-01-31"), "A dispute", actor); err != nil {
		t.Fatal(err)
	}
	// Ona: a passport with no copy, removed.
	onaParams := passportParams(t, ona, uuid.Nil)
	onaParams.New = &NewEmployee{FirstName: "Ona", LastName: "Bandomoji"}
	onaParams.Surname, onaParams.GivenNames, onaParams.Copies = "Bandomoji", "Ona", nil
	o1, err := svc.Save(ctx, onaParams, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(ctx, o1.ID, actor); err != nil {
		t.Fatal(err)
	}

	inVault := snapshot(t, owner, vaultRows)
	exec(down)
	if moved() {
		t.Fatal("after the down, the scans still point at the vault")
	}
	if got := snapshot(t, owner, vaultRows); len(got[0])+len(got[3])+len(got[6]) != 0 {
		t.Errorf("the down left the vault's identity rows: %v", got)
	}
	inPersonnel := snapshot(t, owner, personnelRows)
	for i, want := range []int{2, 2, 4, 4, 1} {
		if len(inPersonnel[i]) != want {
			t.Errorf("%s: %d rows, want %d", personnelRows[i], len(inPersonnel[i]), want)
		}
	}

	exec(up)
	if !moved() {
		t.Fatal("after the up, the scans do not point at the vault")
	}
	sameRows(t, "moved back", vaultRows, snapshot(t, owner, vaultRows), inVault)
	if got := snapshot(t, owner, personnelRows); len(got[0])+len(got[1])+len(got[2])+len(got[3]) != 0 {
		t.Errorf("the up left personnel.*'s rows: %v", got)
	}

	// The moved documents open with their keys, and are changed by the code.
	shown, err := svc.Show(ctx, j2.ID, actor, EveryDocument)
	if err != nil || shown.Fields.Number != "91234568" || shown.Document.SupersededAt != nil {
		t.Fatalf("show the current passport = %+v, %v", shown, err)
	}
	if old, err := svc.Show(ctx, j1.ID, actor, EveryDocument); err != nil || old.Document.SupersededAt == nil {
		t.Fatalf("show the superseded passport = %+v, %v", old, err)
	}
	if b, err := svc.ShowCopy(ctx, j3.ID, SideFront, actor, EveryDocument); err != nil || !bytes.Equal(b, front) {
		t.Fatalf("the card's front = %d bytes, %v", len(b), err)
	}
	if err := svc.SetEmployeeRecord(ctx, j3.ID, true, actor); err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(ctx, j2.ID, actor); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM personnel.scans WHERE id = $1 AND document_id = $2`, scan, j1.ID); n != 1 {
		t.Errorf("the kept scan saved as the first passport: %d", n)
	}
	changed := snapshot(t, owner, vaultRows)
	exec(down)
	exec(up)
	sameRows(t, "changed, moved back", vaultRows, snapshot(t, owner, vaultRows), changed)

	// Shredding through the code: the hold lifted, Jonas goes (his kept scan
	// too); Ona, removed but not ended, stays.
	if _, err := svc.SetHold(ctx, j1.EmployeeID, nil, "", actor); err != nil {
		t.Fatal(err)
	}
	if res, err := svc.ShredDue(ctx, 36, quiet); err != nil || res.Files != 1 || res.Failed != 0 {
		t.Fatalf("shred = %+v, %v", res, err)
	}
	if n := count(t, owner, `SELECT count(*) FROM personnel.scans WHERE id = $1`, scan); n != 0 {
		t.Errorf("the shredded passport's kept scan is left")
	}
	shredded := snapshot(t, owner, vaultRows)
	exec(down)
	if got := snapshot(t, owner, personnelRows); len(got[0]) != 1 || len(got[2]) != 1 || len(got[3]) != 0 {
		t.Errorf("after the shredding, the down gave personnel.* %v", got)
	}
	exec(up)
	sameRows(t, "shredded, moved back", vaultRows, snapshot(t, owner, vaultRows), shredded)
}
