package qualification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/competence/topology"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// TestPostgresCards runs on the migrated database: a card saved, kept rows
// keeping when they were added, a role change, the event, a person not live,
// and a stranger as actor.
func TestPostgresCards(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on;
		TRUNCATE identity.users, identity.auth_events, users, audit_events, audit_seals, audit_purges CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	topologies := topology.NewService(topology.NewPostgresRepository(pool))
	if err := topologies.EnsureSeeded(ctx); err != nil {
		t.Fatal(err)
	}
	actor, person, gone := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'Actor', now(), now(), $1, $1)`, actor); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		id      uuid.UUID
		deleted bool
	}{{person, false}, {gone, true}} {
		if _, err := pool.Exec(ctx, `INSERT INTO employees (id, first_name, last_name, created_at, updated_at, created_by_user_id, updated_by_user_id,
			deleted_at, deleted_by_user_id) VALUES ($1, 'Jonas', 'Petraitis', now(), now(), $2, $2,
			CASE WHEN $3 THEN now() END, CASE WHEN $3 THEN $2::uuid END)`, e.id, actor, e.deleted); err != nil {
			t.Fatal(err)
		}
	}
	first := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	clock := first
	svc := NewService(NewPostgresRepository(pool), topologies, WithClock(func() time.Time { return clock }))

	if v, err := svc.Get(ctx, person); err != nil || len(v.Holdings) != 0 || v.TopologyVersion != 0 || v.LatestVersion != 1 {
		t.Fatalf("before any save: %+v, %v", v, err)
	}
	rec := uuid.NewString()
	hs := []topology.Holding{
		{Path: "positions", Tag: "pipefitter", Role: topology.RoleMain},
		{Path: "positions", Tag: "steel_fitter", Role: topology.RoleAdditional},
		{Path: "positions/pipefitter/level", Tag: "l1"},
		{Path: "positions/steel_fitter/level", Tag: "l2"},
		{Path: "welding/process", Tag: "tig", Record: rec},
		{Path: "welding/scope", Tag: "plate", Record: rec},
	}
	if v, err := svc.Save(ctx, person, hs, actor); err != nil || len(v.Holdings) != 6 || v.TopologyVersion != 1 {
		t.Fatalf("save = %+v, %v", v, err)
	}

	// Steel Fitter becomes Main, Pipefitter goes with its Level: the rest keep when they were added.
	clock = first.Add(time.Hour)
	hs2 := []topology.Holding{
		{Path: "positions", Tag: "steel_fitter", Role: topology.RoleMain},
		{Path: "positions/steel_fitter/level", Tag: "l2"},
		{Path: "welding/process", Tag: "tig", Record: rec},
		{Path: "welding/scope", Tag: "plate", Record: rec},
	}
	if _, err := svc.Save(ctx, person, hs2, actor); err != nil {
		t.Fatal(err)
	}
	var kept, renewed time.Time
	if err := pool.QueryRow(ctx, `SELECT added_at FROM competence.person_tags WHERE employee_id = $1 AND path = 'welding/scope'`, person).Scan(&kept); err != nil || !kept.Equal(first) {
		t.Errorf("a kept row's added_at = %v, %v; want %v", kept, err, first)
	}
	if err := pool.QueryRow(ctx, `SELECT added_at FROM competence.person_tags WHERE employee_id = $1 AND path = 'positions' AND role = 'main'`, person).Scan(&renewed); err != nil || !renewed.Equal(clock) {
		t.Errorf("the re-roled position's added_at = %v, %v; want %v", renewed, err, clock)
	}
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE event = $1 AND entity_id = $2`, EventChanged, person).Scan(&events); err != nil || events != 2 {
		t.Errorf("events = %d, %v", events, err)
	}
	v, err := svc.Get(ctx, person)
	if err != nil || len(v.Holdings) != 4 || v.Holdings[0].Path != "positions" || v.Holdings[0].Role != topology.RoleMain {
		t.Fatalf("Get = %+v, %v", v, err)
	}

	if _, err := svc.Get(ctx, gone); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted person: Get err = %v", err)
	}
	if _, err := svc.Save(ctx, gone, nil, actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted person: Save err = %v", err)
	}
	if _, err := svc.Save(ctx, person, hs, uuid.New()); !errors.Is(err, ErrActorNotFound) {
		t.Errorf("a stranger as actor: %v", err)
	}
}
