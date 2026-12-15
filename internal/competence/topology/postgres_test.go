package topology

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, _ := newTestPoolDSN(t)
	return pool
}

func newTestPoolDSN(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, dsn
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

// TestPostgresTopologyDraft runs the draft's life as the API's role ppe_app:
// two Edit drafts at once make one draft, an edit, Publish (the draft
// becomes published and then never changes) with its event, a later draft
// discarded with its event, and an unknown actor refused.
func TestPostgresTopologyDraft(t *testing.T) {
	owner, dsn := newTestPoolDSN(t)
	ctx := context.Background()
	if _, err := owner.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on;
		TRUNCATE identity.users, identity.auth_events, users, audit_events, audit_seals, audit_purges CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	actor := uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatal(err)
	}
	app := dbtest.AppPool(t, owner, dsn)
	svc := NewService(NewPostgresRepository(app))
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { _, errs[i] = svc.StartDraft(ctx, actor) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("two Edit drafts: %v", errs)
	}
	d, err := svc.Draft(ctx, actor)
	if err != nil || d.Number != 2 || d.CreatedByUserID == nil || *d.CreatedByUserID != actor {
		t.Fatalf("draft = %+v, %v", d.Summary, err)
	}
	var drafts int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM competence.topology_versions WHERE state = 'draft'`).Scan(&drafts); err != nil || drafts != 1 {
		t.Fatalf("drafts = %d, %v", drafts, err)
	}

	tag, _ := d.Body.Tag("plastic")
	tag.Retired = true
	if d, err = svc.SaveTag(ctx, tag, nil, actor); err != nil || len(d.Changes) != 1 {
		t.Fatalf("retire Plastic: %+v, %v", d.Changes, err)
	}
	if _, err := svc.SaveTag(ctx, tag, nil, uuid.New()); !errors.Is(err, ErrActorNotFound) {
		t.Errorf("unknown actor: %v", err)
	}
	v, err := svc.Publish(ctx, d.UpdatedAt, actor)
	if err != nil || v.State != Published {
		t.Fatalf("publish: %+v, %v", v.Summary, err)
	}
	latest, err := svc.Latest(ctx)
	if err != nil || latest.Number != 2 || latest.PublishedAt == nil {
		t.Fatalf("latest = %+v, %v", latest.Summary, err)
	}
	if got, _ := latest.Body.Tag("plastic"); !got.Retired {
		t.Error("version 2 does not retire Plastic")
	}
	if _, err := app.Exec(ctx, `UPDATE competence.topology_versions SET note = 'x' WHERE number = 2`); err == nil {
		t.Error("the published version 2 was changed")
	}

	if _, err := svc.StartDraft(ctx, actor); err != nil {
		t.Fatal(err)
	}
	// A live lock goes with the draft discarded (the cascade, as ppe_app, past the guard).
	if _, err := svc.Lock(ctx, "group:level", nil, actor); err != nil {
		t.Fatal(err)
	}
	if err := svc.Discard(ctx, actor); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM competence.topology_locks`).Scan(&left); err != nil || left != 0 {
		t.Errorf("locks after Discard = %d, %v", left, err)
	}
	if _, err := svc.Draft(ctx, actor); !errors.Is(err, ErrNoDraft) {
		t.Errorf("after Discard: %v", err)
	}
	rows, err := owner.Query(ctx, `SELECT event, entity_type, entity_id FROM audit_events ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var ev, typ string
		var id uuid.UUID
		if err := rows.Scan(&ev, &typ, &id); err != nil {
			t.Fatal(err)
		}
		if typ != Entity || id != AuditEntityID {
			t.Errorf("%s on %s %s", ev, typ, id)
		}
		got = append(got, ev)
	}
	if len(got) != 2 || got[0] != EventPublished || got[1] != EventDraftDiscarded {
		t.Errorf("events = %v", got)
	}
}
