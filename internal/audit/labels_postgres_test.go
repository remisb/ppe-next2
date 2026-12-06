package audit

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// The Audit log names a role from access, and once deleted from its last
// event (A12-2a); a role given or taken as "role → user".
func TestPostgresRoleLabels(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ana, kept, gone := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, name, password_hash, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, $2, 'Ana', 'h', now(), now(), $1, $1)`, ana, ana.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO access.roles (id, name, created_at, updated_at) VALUES ($1, $2, now(), now())`, kept, "Store "+kept.String()[:8]); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	grant := uuid.New()
	for _, ev := range []Event{
		{ID: uuid.New(), Event: "access.role_deleted", EntityType: "access.role", EntityID: gone, OccurredAt: at,
			Before: []byte(`{"name": "Old desk", "actions": []}`)},
		{ID: uuid.New(), Event: "access.grant_added", EntityType: "access.grant", EntityID: grant, OccurredAt: at,
			After: []byte(`{"principal_kind": "user", "principal_id": "` + ana.String() + `", "role_id": "` + kept.String() + `", "scope_type": "tenant"}`)},
	} {
		if err := Insert(ctx, pool, ev); err != nil {
			t.Fatal(err)
		}
	}
	store := NewPostgresStore(pool)
	for id, want := range map[uuid.UUID]struct {
		label   string
		deleted bool
	}{
		gone:  {"Old desk", true},
		grant: {"Store " + kept.String()[:8] + " → Ana", false},
	} {
		entries, err := store.List(ctx, Query{EntityID: &id, Limit: 5})
		if err != nil || len(entries) != 1 {
			t.Fatalf("List(%s) = %d entries, %v", id, len(entries), err)
		}
		e := entries[0]
		if e.EntityLabel == nil || *e.EntityLabel != want.label || e.EntityDeleted != want.deleted {
			t.Errorf("%s: label %v, deleted %v; want %q, %v", e.Event, e.EntityLabel, e.EntityDeleted, want.label, want.deleted)
		}
	}
}
