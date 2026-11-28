package document

import (
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/sealbox"
)

// api -rewrap personnel, as ppe_app: a person's data key is sealed again under
// the new master key, opens with it alone, and a key changed meanwhile is kept.
func TestPostgresRewrapSubjectKeys(t *testing.T) {
	svc, owner, actor := pgSetup(t)
	ctx := context.Background()
	doc, err := svc.Save(ctx, passportParams(t, jonas, uuid.Nil), actor)
	if err != nil {
		t.Fatal(err)
	}
	old, fresh := bytes.Repeat([]byte{7}, sealbox.KeySize), bytes.Repeat([]byte{8}, sealbox.KeySize)
	next, _ := sealbox.NewKeyring(2, map[int16][]byte{1: old, 2: fresh})
	app := dbtest.AppPool(t, owner, dbtest.DSN(t))
	table := NewPostgresRepository(app).SubjectKeys()

	res, err := sealbox.Rewrap(ctx, next, table, SubjectKeyContext)
	if err != nil || res.Key != 2 || res.Resealed != 1 || res.Changed != 0 || len(res.NotOpened) != 0 {
		t.Fatalf("rewrap = %+v, %v", res, err)
	}
	var sealed []byte
	var keyID int16
	if err := owner.QueryRow(ctx, `SELECT sealed_key, key_id FROM personnel.subject_keys WHERE employee_id = $1`, doc.EmployeeID).Scan(&sealed, &keyID); err != nil {
		t.Fatal(err)
	}
	onlyNew, _ := sealbox.NewKeyring(2, map[int16][]byte{2: fresh})
	if _, err := (Keys{Master: onlyNew}).openDataKey(doc.EmployeeID, sealed, keyID); keyID != 2 || err != nil {
		t.Fatalf("data key under key %d with the new key alone: %v", keyID, err)
	}
	if again, err := sealbox.Rewrap(ctx, next, table, SubjectKeyContext); err != nil || again.Resealed != 0 {
		t.Errorf("second run = %+v, %v", again, err)
	}
	var wrote bool
	if err := app.QueryRow(ctx, `SELECT personnel.rewrap_subject_key($1, $2, $3, $4)`, doc.EmployeeID, sealed, int16(2), []byte("not what is stored")).Scan(&wrote); err != nil || wrote {
		t.Errorf("a stale old value wrote %v, %v", wrote, err)
	}
}
