package topology

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestPostgresTopology runs on the migrated database: version 1 as 0092
// seeded it, the guard on published versions, one draft at most, and the
// seed put back after TRUNCATE users CASCADE took it.
func TestPostgresTopology(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewService(NewPostgresRepository(pool))
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on;
		TRUNCATE identity.users, identity.auth_events, users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if _, err := svc.Latest(ctx); !errors.Is(err, ErrNonePublished) {
		t.Fatalf("emptied: Latest err = %v", err)
	}
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatalf("again: %v", err)
	}

	v, err := svc.Latest(ctx)
	if err != nil || v.Number != 1 || v.State != Published || v.Note != SeedNote || v.PublishedAt == nil || v.CreatedByUserID != nil {
		t.Fatalf("Latest = %+v, %v", v.Summary, err)
	}
	got, _ := json.Marshal(v.Body)
	want, _ := json.Marshal(Seed())
	if string(got) != string(want) {
		t.Error("version 1's body is not the seed")
	}
	if problems := Check(v.Body); len(problems) != 0 {
		t.Errorf("the seed does not pass Check: %v", problems)
	}
	list, err := svc.Versions(ctx)
	if err != nil || len(list) != 1 || list[0].Number != 1 {
		t.Fatalf("Versions = %+v, %v", list, err)
	}
	if _, err := svc.Version(ctx, 2); !errors.Is(err, ErrNotFound) {
		t.Errorf("Version(2) err = %v", err)
	}

	// A published version never changes; there is one draft at most.
	if _, err := pool.Exec(ctx, `UPDATE competence.topology_versions SET note = 'x' WHERE number = 1`); err == nil {
		t.Error("a published version was changed")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM competence.topology_versions WHERE number = 1`); err == nil {
		t.Error("a published version was deleted")
	}
	body, _ := json.Marshal(Seed())
	draft := `INSERT INTO competence.topology_versions (number, state, body, created_at, updated_at) VALUES ($1, 'draft', $2, now(), now())`
	if _, err := pool.Exec(ctx, draft, 2, body); err != nil {
		t.Fatalf("draft: %v", err)
	}
	if _, err := pool.Exec(ctx, draft, 3, body); err == nil {
		t.Error("a second draft was taken")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM competence.topology_versions WHERE number = 2`); err != nil {
		t.Errorf("discarding the draft: %v", err)
	}
	if _, err := pool.Exec(ctx, draft, 4, []byte(`{"format":"ppe.topology.v0"}`)); err == nil {
		t.Error("a body of another format was taken")
	}
}
