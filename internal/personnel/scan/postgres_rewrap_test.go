package scan

import (
	"bytes"
	"context"
	"testing"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/personnel/document"
	"github.com/remisb/ppe-next2/internal/sealbox"
)

// api -rewrap personnel, as ppe_app: a kept scan's data key is sealed again
// under the new master key and opens with it alone.
func TestPostgresRewrapScanKeys(t *testing.T) {
	svc, owner, _, me, _ := pgSetup(t)
	ctx := context.Background()
	kept, err := svc.Keep(ctx, jonas, [][]byte{jpegOf(t, 40, 30)}, me)
	if err != nil {
		t.Fatal(err)
	}
	old, fresh := bytes.Repeat([]byte{7}, sealbox.KeySize), bytes.Repeat([]byte{8}, sealbox.KeySize)
	next, _ := sealbox.NewKeyring(2, map[int16][]byte{1: old, 2: fresh})
	app := dbtest.AppPool(t, owner, dbtest.DSN(t))
	res, err := sealbox.Rewrap(ctx, next, NewPostgresRepository(app).ScanKeys(), KeyContext)
	if err != nil || res.Resealed != 1 || res.Changed != 0 {
		t.Fatalf("rewrap = %+v, %v", res, err)
	}
	var sealed []byte
	var keyID int16
	if err := owner.QueryRow(ctx, `SELECT sealed_key, key_id FROM personnel.scans WHERE id = $1`, kept.ID).Scan(&sealed, &keyID); err != nil {
		t.Fatal(err)
	}
	onlyNew, _ := sealbox.NewKeyring(2, map[int16][]byte{2: fresh})
	if _, err := (document.Keys{Master: onlyNew}).OpenDataKey(sealed, keyID, KeyContext(kept.ID.String())); keyID != 2 || err != nil {
		t.Fatalf("scan key under key %d with the new key alone: %v", keyID, err)
	}
}
