package audit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/remisb/foundation/kit"
)

// A foundation module's event, recorded through Auditor, is stored as the
// same event written by Insert: every column but its id, and its seal line.
func TestPostgresAuditorWritesAsInsert(t *testing.T) {
	owner, app := sealPools(t)
	ctx := context.Background()
	user, token := uuid.New(), uuid.New()
	if _, err := owner.Exec(ctx, `INSERT INTO users (id, email, name, password_hash, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'auditor@example.com', 'Auditor', 'x', now(), now(), $1, $1)`, user); err != nil {
		t.Fatal(err)
	}
	session := uuid.New()
	rctx := WithRequest(ctx, Request{ID: "req-a11-7", SessionID: session, Source: SourceAdmin})
	store := NewPostgresStore(app)
	at := time.Date(2026, 12, 6, 10, 0, 0, 123456000, time.UTC)

	cases := []struct {
		name          string
		actor         kit.Principal
		twinActor     *uuid.UUID
		before, after json.RawMessage
	}{
		{"user", kit.Principal{Kind: kit.PrincipalUser, ID: user, UserID: user}, &user, json.RawMessage(`{"a": 1}`), json.RawMessage(`{"a": 2}`)},
		{"token", kit.Principal{Kind: kit.PrincipalAPIToken, ID: token, UserID: user}, &user, nil, json.RawMessage(`{"b": "x"}`)},
		{"system", kit.Principal{Kind: kit.PrincipalSystem}, nil, nil, json.RawMessage(`{"c": true}`)},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			when := at.Add(time.Duration(i) * time.Minute)
			kev := kit.Event{
				ID: uuid.New(), Actor: c.actor, Name: "launcher.app_created", EntityType: "launcher_app",
				EntityID: uuid.New(), At: when, Before: c.before, After: c.after,
			}
			twin := Event{
				ID: uuid.New(), ActorUserID: c.twinActor, Event: kev.Name, EntityType: kev.EntityType,
				EntityID: kev.EntityID, OccurredAt: when, Before: c.before, After: c.after,
			}
			tx, err := app.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
			if err := (Auditor{}).Record(rctx, tx, kev); err != nil {
				t.Fatalf("Record: %v", err)
			}
			if err := Insert(rctx, tx, twin); err != nil {
				t.Fatalf("Insert: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}

			rows := map[uuid.UUID]Row{}
			if err := store.EachRow(ctx, when, when.Add(time.Second), func(r Row) error {
				rows[r.ID] = r
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			got, okGot := rows[kev.ID]
			want, okWant := rows[twin.ID]
			if !okGot || !okWant {
				t.Fatalf("rows = %v, want both events", rows)
			}
			if got.RequestID == nil || *got.RequestID != "req-a11-7" ||
				got.SessionID == nil || *got.SessionID != session ||
				got.Source == nil || *got.Source != string(SourceAdmin) {
				t.Errorf("request columns = %v %v %v, want the request's", got.RequestID, got.SessionID, got.Source)
			}
			if (got.Before == nil) != (c.before == nil) {
				t.Errorf("before = %v, want NULL exactly when the event has none", got.Before)
			}
			got.ID, want.ID = uuid.Nil, uuid.Nil
			if g, w := string(got.line()), string(want.line()); g != w {
				t.Errorf("seal line\n got %s\nwant %s", g, w)
			}
		})
	}

	count := func(ids ...uuid.UUID) int {
		t.Helper()
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE id = ANY($1)`, ids).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	event := func(name string, actor kit.Principal) kit.Event {
		return kit.Event{ID: uuid.New(), Actor: actor, Name: name, EntityType: "launcher_app", EntityID: uuid.New(), At: at}
	}
	userActor := kit.Principal{Kind: kit.PrincipalUser, ID: user, UserID: user}

	t.Run("no transaction", func(t *testing.T) {
		ev := event("launcher.app_created", userActor)
		if err := (Auditor{}).Record(rctx, nil, ev); !errors.Is(err, errNoTx) {
			t.Errorf("Record(nil tx) = %v, want errNoTx", err)
		}
		if n := count(ev.ID); n != 0 {
			t.Errorf("%d rows written without a transaction", n)
		}
	})

	t.Run("a refused event writes none of the batch", func(t *testing.T) {
		good, bad := event("launcher.app_created", userActor), event("launcher.app_updated", kit.Principal{})
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := (Auditor{}).Record(rctx, tx, good, bad); err == nil || !strings.Contains(err.Error(), "names no actor") {
			t.Errorf("Record = %v, want the actorless event refused", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(good.ID, bad.ID); n != 0 {
			t.Errorf("%d rows written from a refused batch", n)
		}
	})

	t.Run("a missing time is the clock's", func(t *testing.T) {
		ev := event("launcher.app_created", userActor)
		ev.At = time.Time{}
		clock := time.Date(2026, 12, 7, 8, 30, 0, 654321000, time.UTC)
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := (Auditor{Now: func() time.Time { return clock }}).Record(rctx, tx, ev); err != nil {
			t.Fatalf("Record: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		var got time.Time
		if err := owner.QueryRow(ctx, `SELECT occurred_at FROM audit_events WHERE id = $1`, ev.ID).Scan(&got); err != nil || !got.Equal(clock) {
			t.Errorf("occurred_at = %v, %v; want the clock's %v", got, err, clock)
		}
	})

	t.Run("in order, with the change's transaction", func(t *testing.T) {
		evs := []kit.Event{event("launcher.app_created", userActor), event("launcher.app_updated", userActor), event("launcher.app_retired", userActor)}
		ids := []uuid.UUID{evs[0].ID, evs[1].ID, evs[2].ID}
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := (Auditor{}).Record(rctx, tx, evs...); err != nil {
			t.Fatalf("Record: %v", err)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE id = ANY($1)`, ids).Scan(&n); err != nil || n != 3 {
			t.Fatalf("in the transaction: %d rows, %v; want 3", n, err)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(ids...); n != 0 {
			t.Errorf("%d rows kept after the change rolled back", n)
		}
	})

	t.Run("an unknown user", func(t *testing.T) {
		stranger := uuid.New()
		evs := []kit.Event{
			event("launcher.app_created", userActor),
			event("launcher.app_updated", kit.Principal{Kind: kit.PrincipalUser, ID: stranger, UserID: stranger}),
			event("launcher.app_retired", userActor),
		}
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // the test's end
		err = (Auditor{}).Record(rctx, tx, evs...)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23503" {
			t.Fatalf("Record = %v, want a 23503 the caller can read", err)
		}
		// Events go in order and stop at the first failure: the second one.
		if !strings.Contains(err.Error(), "launcher.app_updated") {
			t.Errorf("Record = %v, want the failed event named", err)
		}
	})
}
