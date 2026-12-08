package main

import (
	"context"
	"crypto/sha256"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/db"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// Migration 0080 (A12-4d) drops PPE's own sign-in tables and columns, frozen
// since 0079, after copying into identity, ended, the sign-ins 0079 did not
// (held by a refresh token alone, or ended before), so the Audit log and
// Usage keep their browser. Its down recreates the structure, empty. The test
// reverts 0080, seeds the old tables, migrates again and checks every row,
// then down and up round-trip.
func TestPostgresFrozenSignInGone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	file := func(name string) string {
		t.Helper()
		b, err := os.ReadFile("../../internal/db/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%.60s: %v", sql, err)
		}
	}
	up, down := file("0080_frozen_sign_in_gone.up.sql"), file("0080_frozen_sign_in_gone.down.sql")
	// Whatever happens, the package's other tests find 0080 and the grants.
	t.Cleanup(func() {
		ctx := context.Background()
		var has bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('public.user_sessions') IS NOT NULL`).Scan(&has); err == nil && has {
			_, _ = pool.Exec(ctx, up)
		}
		_, _ = pool.Exec(ctx, db.Grants())
	})
	gone := func(when string) {
		t.Helper()
		var tables, funcs, cols int
		err := pool.QueryRow(ctx, `SELECT
				(SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('user_sessions', 'auth_events')),
				(SELECT count(*) FROM pg_proc WHERE pronamespace = 'public'::regnamespace AND proname IN ('auth_events_guard', 'purge_auth_events')),
				(SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'users'
					AND column_name IN ('email', 'password_hash', 'is_active', 'last_sign_in_at'))`).Scan(&tables, &funcs, &cols)
		if err != nil || tables+funcs+cols != 0 {
			t.Errorf("%s: %d tables, %d functions, %d columns left, %v", when, tables, funcs, cols, err)
		}
	}

	exec(`SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`)
	exec(down)

	// As production holds them at A12-4c: a user in PPE's row and identity's,
	// a sign-in 0079 copied, one held by a refresh token alone and one that
	// ended before 0079.
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	future := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Microsecond)
	ann, copied, refreshOnly, ended := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO users (id, name, language, created_at, updated_at, created_by_user_id, updated_by_user_id, email)
		VALUES ($1, 'Ann', 'en', $2, $2, $1, $1, 'ann@example.com')`, ann, at)
	exec(`INSERT INTO identity.users (id, email, name, locale, active, created_at, updated_at) VALUES ($1, 'ann@example.com', 'Ann', 'en', true, $2, $2)`, ann, at)
	copiedSum := sha256.Sum256([]byte("a-copied-token"))
	exec(`INSERT INTO identity.sessions (id, token_hash, user_id, keep_signed_in, created_at, authenticated_at, aal, amr,
			last_used_at, idle_expires_at, expires_at, user_agent, ip)
		VALUES ($1, $2, $3, true, $4, $4, 1, '{pwd}', $4, $5, $5, 'Edge', '203.0.113.1')`, copied, copiedSum[:], ann, at, future)
	exec(`INSERT INTO user_sessions (id, user_id, seed, generation, rotated_at, keep_signed_in, created_at, authenticated_at,
			last_used_at, idle_expires_at, expires_at, user_agent, ip, token_hash, ended_at, end_reason)
		VALUES ($1, $4, 's', 1, $5, true, $5, $5, $5, $6, $6, 'Edge (old)', '203.0.113.1', $7, NULL, NULL),
			($2, $4, 's', 3, $5, true, $5, $5, $5, $6, $6, 'Firefox', '203.0.113.2', NULL, NULL, NULL),
			($3, $4, 's', 1, $5, false, $5, $5, $5, $6, $6, 'Safari', '203.0.113.3', NULL, $5, 'password_changed')`,
		copied, refreshOnly, ended, ann, at, future, copiedSum[:])

	exec(up)
	exec(db.Grants())
	gone("after up")
	type row struct {
		ua, reason string
		ended      *time.Time
		aal        int
		hashLen    int
	}
	read := func(id uuid.UUID) (row, int) {
		t.Helper()
		var r row
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM identity.sessions WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			if err := pool.QueryRow(ctx, `SELECT user_agent, coalesce(end_reason, ''), ended_at, aal, length(token_hash) FROM identity.sessions WHERE id = $1`, id).
				Scan(&r.ua, &r.reason, &r.ended, &r.aal, &r.hashLen); err != nil {
				t.Fatal(err)
			}
		}
		return r, n
	}
	// The copied sign-in is identity's as it was, live; the others are there,
	// ended, with their browser.
	if r, n := read(copied); n != 1 || r.ua != "Edge" || r.ended != nil {
		t.Errorf("the sign-in 0079 copied: %d rows, %+v", n, r)
	}
	if r, n := read(refreshOnly); n != 1 || r.ua != "Firefox" || r.reason != "signed_out" || r.ended == nil || r.ended.After(time.Now()) || r.aal != 1 || r.hashLen != 32 {
		t.Errorf("the refresh-only sign-in: %d rows, %+v", n, r)
	}
	if r, n := read(ended); n != 1 || r.ua != "Safari" || r.reason != "password_changed" || r.ended == nil || !r.ended.Equal(at) {
		t.Errorf("the sign-in ended before 0079: %d rows, %+v", n, r)
	}
	// Its token is no token: no two hashes alike, none a known token's.
	var distinct int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT token_hash) FROM identity.sessions WHERE id = ANY($1)`, []uuid.UUID{copied, refreshOnly, ended}).Scan(&distinct); err != nil || distinct != 3 {
		t.Errorf("token hashes: %d distinct, %v", distinct, err)
	}
	// The Audit log reads a sign-in's browser from identity alone now: an
	// event made in the refresh-only sign-in still shows it.
	evID := uuid.New()
	ev := audit.Event{ID: evID, ActorUserID: &ann, Event: "user.created", EntityType: "user", EntityID: ann, OccurredAt: at}
	if err := audit.Insert(audit.WithRequest(ctx, audit.Request{SessionID: refreshOnly, Source: audit.SourceAPI}), pool, ev); err != nil {
		t.Fatal(err)
	}
	entries, err := audit.NewPostgresStore(pool).List(ctx, audit.Query{ID: &evID, Limit: 1})
	if err != nil || len(entries) != 1 || entries[0].SessionUserAgent == nil || *entries[0].SessionUserAgent != "Firefox" {
		t.Errorf("the browser the Audit log shows: %+v, %v", entries, err)
	}

	// Down recreates the structure, empty; up again copies nothing twice.
	exec(down)
	var sessions, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM user_sessions), (SELECT count(*) FROM auth_events)`).Scan(&sessions, &events); err != nil || sessions+events != 0 {
		t.Errorf("after down: %d sessions, %d events, %v", sessions, events, err)
	}
	exec(up)
	exec(db.Grants())
	gone("after down and up")
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM identity.sessions`).Scan(&sessions); err != nil || sessions != 3 {
		t.Errorf("after down and up: %d sign-ins in identity, want 3, %v", sessions, err)
	}
}
