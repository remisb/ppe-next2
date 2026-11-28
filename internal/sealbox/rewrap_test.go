package sealbox

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// memTable is a Rewrapper in memory; changed marks ids someone changes
// between the read and the write.
type memTable struct {
	rows    map[string]Sealed
	changed map[string]bool
}

func (m *memTable) NotUnder(_ context.Context, keyID int16, after string, limit int) ([]Sealed, error) {
	var ids []string
	for id, r := range m.rows {
		if r.KeyID != keyID && id > after {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	out := make([]Sealed, len(ids))
	for i, id := range ids {
		out[i] = m.rows[id]
	}
	return out, nil
}

func (m *memTable) Replace(_ context.Context, next Sealed, old []byte) (bool, error) {
	if m.changed[next.ID] || !bytes.Equal(m.rows[next.ID].Sealed, old) {
		return false, nil
	}
	m.rows[next.ID] = next
	return true, nil
}

func ctxOf(id string) []byte { return []byte("ppe.test.v1|" + id) }

func TestRewrap(t *testing.T) {
	k1, k2, k3 := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{3}, 32)
	old, _ := NewKeyring(1, map[int16][]byte{1: k1})
	stranger, _ := NewKeyring(3, map[int16][]byte{3: k3})
	table := &memTable{rows: map[string]Sealed{}, changed: map[string]bool{"id-007": true}}
	// More than a page, so paging is exercised.
	for i := range RewrapPage + 50 {
		id := fmt.Sprintf("id-%03d", i)
		ring := old
		if i == 3 {
			ring = stranger // under a key the new keyring does not have
		}
		sealed, keyID, err := ring.Seal([]byte("secret "+id), ctxOf(id))
		if err != nil {
			t.Fatal(err)
		}
		table.rows[id] = Sealed{ID: id, Sealed: sealed, KeyID: keyID}
	}

	next, _ := NewKeyring(2, map[int16][]byte{1: k1, 2: k2})
	res, err := Rewrap(context.Background(), next, table, ctxOf)
	if err != nil {
		t.Fatal(err)
	}
	if res.Key != 2 || res.Resealed != RewrapPage+50-2 || res.Changed != 1 || res.NotOpened[3] != 1 {
		t.Fatalf("result = %+v", res)
	}
	onlyNew, _ := NewKeyring(2, map[int16][]byte{2: k2})
	for id, r := range table.rows {
		if id == "id-003" || id == "id-007" {
			continue
		}
		plain, err := onlyNew.Open(r.Sealed, r.KeyID, ctxOf(id))
		if err != nil || !strings.HasSuffix(string(plain), id) {
			t.Fatalf("%s under the new key alone: %q, %v", id, plain, err)
		}
	}
	// A second run finds nothing left that opens.
	again, err := Rewrap(context.Background(), next, table, ctxOf)
	if err != nil || again.Resealed != 0 || again.NotOpened[3] != 1 {
		t.Errorf("second run = %+v, %v", again, err)
	}
	if _, err := Rewrap(context.Background(), nil, table, ctxOf); err == nil {
		t.Error("no keyring must be an error")
	}
}
