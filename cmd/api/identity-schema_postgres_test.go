package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	accessmod "github.com/remisb/foundation/access"
	"github.com/remisb/foundation/identity/identitypg"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/migrate"

	"github.com/remisb/ppe-next2/internal/db"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/platform/ppeidentity"
)

// This site's migration 0079 and the foundation's identity module
// (identitypg's migration set) make the same schema identity: the module's
// code, its error mapping by constraint name and its security log's
// trigger and purge rely on it. The module's SQL runs in a transaction
// beside this site's schema, renamed for the moment, and is rolled back.
// Unlike access's, identity's schema has functions and triggers, compared
// too.
func TestPostgresIdentitySchemaIsTheModules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reg, err := kit.NewRegistry(identitypg.Module{})
	if err != nil {
		t.Fatal(err)
	}
	var files []migrate.File
	for _, set := range reg.MigrationSets() {
		if set.Schema == "identity" {
			if files, err = migrate.Files(set); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(files) < 5 {
		t.Fatalf("the registry has %d migrations for schema identity", len(files))
	}
	read := func(tx pgx.Tx) ([]string, error) {
		tables, err := schemaLines(ctx, tx, "identity", "identity_site")
		if err != nil {
			return nil, err
		}
		routines, err := routineLines(ctx, tx, "identity", "identity_site")
		return append(tables, routines...), err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		site, err := read(tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER SCHEMA identity RENAME TO identity_site; CREATE SCHEMA identity`); err != nil {
			return err
		}
		for _, f := range files {
			if _, err := tx.Exec(ctx, f.SQL); err != nil {
				t.Errorf("the module's %s: %v", f.Name, err)
				return nil
			}
		}
		module, err := read(tx)
		if err != nil {
			return err
		}
		if len(site) < 60 || len(module) < 60 {
			t.Errorf("read %d lines of this site's schema and %d of the module's", len(site), len(module))
		}
		for _, s := range site {
			if !slices.Contains(module, s) {
				t.Errorf("only this site's schema has %s", s)
			}
		}
		for _, s := range module {
			if !slices.Contains(site, s) {
				t.Errorf("only the module's schema has %s", s)
			}
		}
		return pgx.ErrTxClosed // roll back
	})
	if err != nil && err != pgx.ErrTxClosed {
		t.Fatal(err)
	}
}

// routineLines lists schema's functions (their whole definitions) and
// triggers, one each, sorted, with renamed read as schema.
func routineLines(ctx context.Context, tx pgx.Tx, schema, renamed string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT 'function ' || pg_get_functiondef(p.oid)
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = $1
		UNION ALL
		SELECT 'trigger ' || pg_get_triggerdef(g.oid)
		FROM pg_trigger g
		JOIN pg_class c ON c.oid = g.tgrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND NOT g.tgisinternal`, schema)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for i, s := range out {
		out[i] = strings.ReplaceAll(s, renamed+".", schema+".")
	}
	slices.Sort(out)
	return out, nil
}

// Migration 0079 copies A12-3's users, sign-ins and security log into
// identity as production holds them, so nobody signed in by the session
// cookie is signed out; its down gives them back. The test reverts 0080 and
// 0079 (down), seeds the old tables, migrates 0079 again (up) and checks
// every row, then a migrated cookie signs in, and down and up round-trip.
// Its cleanup migrates 0080 again.
func TestPostgresIdentityMigrate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	// Closed after the cleanup below, which puts the migrations back.
	t.Cleanup(pool.Close)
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
	up, down := file("0079_identity.up.sql"), file("0079_identity.down.sql")
	// Whatever happens, the package's other tests find 0079, 0080, 0081 and
	// the grants.
	t.Cleanup(func() {
		ctx := context.Background()
		var has bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_namespace WHERE nspname = 'identity')`).Scan(&has); err == nil && !has {
			_, _ = pool.Exec(ctx, `SET ppe.allow_truncate = on; TRUNCATE users CASCADE`)
			_, _ = pool.Exec(ctx, up)
		}
		if err := pool.QueryRow(ctx, `SELECT to_regclass('public.user_sessions') IS NOT NULL`).Scan(&has); err == nil && has {
			_, _ = pool.Exec(ctx, file("0080_frozen_sign_in_gone.up.sql"))
		}
		_, _ = pool.Exec(ctx, file("0081_mfa_reset.up.sql"))
		_, _ = pool.Exec(ctx, db.Grants())
	})

	exec(`SET LOCAL ppe.allow_truncate = on; SET LOCAL identity.allow_truncate = on; TRUNCATE identity.users, identity.auth_events, users CASCADE`)
	exec(file("0081_mfa_reset.down.sql"))
	exec(file("0080_frozen_sign_in_gone.down.sql"))
	exec(down)

	// A12-3's tables as production holds them.
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	ann, sync, gone := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO users (id, email, name, password_hash, is_active, language, created_at, updated_at, created_by_user_id, updated_by_user_id, last_sign_in_at)
		VALUES ($1, 'Ann@Example.com ', 'Ann', '$2a$10$abcdefghijklmnopqrstuuS4c0b1xH4pG3m3q0xM7xg2Jx1k8Q1m2', true, 'lt', $4, $4, $1, $1, $4),
			($2, 'sync@system.invalid', 'Sync', '!', false, 'en', $4, $4, $1, $1, NULL),
			($3, 'gone@example.com', 'Gone', 'h', true, 'ru', $4, $4, $1, $1, NULL)`, ann, sync, gone, at)
	exec(`UPDATE users SET deleted_at = $2, deleted_by_user_id = $1 WHERE id = $3`, ann, at, gone)
	raw := "a-session-token-from-before"
	sum := sha256.Sum256([]byte(raw))
	live, ended, refreshOnly := uuid.New(), uuid.New(), uuid.New()
	future := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Microsecond)
	exec(`INSERT INTO user_sessions (id, user_id, seed, generation, rotated_at, keep_signed_in, created_at, authenticated_at,
			last_used_at, idle_expires_at, expires_at, ended_at, end_reason, user_agent, ip, token_hash)
		VALUES ($1, $4, 's', 1, $5, true, $5, $5, $5, $6, $6, NULL, NULL, 'Firefox', '203.0.113.1', $7),
			($2, $4, 's', 1, $5, false, $5, $5, $5, $5, $5, $5, 'ended_elsewhere', 'Safari', '203.0.113.2', sha256('other'::bytea)),
			($3, $4, 's', 1, $5, true, $5, $5, $5, $6, $6, NULL, NULL, 'Edge', '203.0.113.3', NULL)`,
		live, ended, refreshOnly, ann, at, future, sum[:])
	annHash, otherHash := sha256.Sum256([]byte("ann@example.com")), sha256.Sum256([]byte("someone@example.com"))
	hash := annHash[:]
	exec(`INSERT INTO auth_events (id, occurred_at, kind, user_id, actor_user_id, email_hash, session_id, reason, ip, user_agent, request_id, source)
		VALUES (gen_random_uuid(), $1, 'sign_in', $2, NULL, $3, $4, NULL, '203.0.113.1', 'Firefox', 'req', 'workwear'),
			(gen_random_uuid(), $1, 'sign_in_failed', NULL, NULL, $5, NULL, 'unknown_email', NULL, NULL, NULL, NULL),
			(gen_random_uuid(), $1, 'session_ended', $2, $2, NULL, $4, 'ended_by_administrator', NULL, NULL, NULL, 'admin')`,
		at, ann, hash, live, otherHash[:])

	exec(up)
	exec(db.Grants())

	type idUser struct {
		email, name, locale string
		hash                *string
		active, deleted     bool
		lastSignIn          *time.Time
	}
	users := map[uuid.UUID]idUser{}
	rows, err := pool.Query(ctx, `SELECT id, email, name, locale, password_hash, active, deleted_at IS NOT NULL, last_sign_in_at FROM identity.users`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		var u idUser
		if err := rows.Scan(&id, &u.email, &u.name, &u.locale, &u.hash, &u.active, &u.deleted, &u.lastSignIn); err != nil {
			t.Fatal(err)
		}
		users[id] = u
	}
	rows.Close()
	if a := users[ann]; len(users) != 3 || a.email != "ann@example.com" || a.name != "Ann" || a.locale != "lt" || a.hash == nil || !a.active || a.deleted || a.lastSignIn == nil || !a.lastSignIn.Equal(at) {
		t.Errorf("Ann = %+v (of %d users)", a, len(users))
	}
	if s := users[sync]; s.hash != nil || s.active {
		t.Errorf("the sync user = %+v, want no password, inactive", s)
	}
	if g := users[gone]; !g.deleted || g.locale != "ru" {
		t.Errorf("the deleted user = %+v", g)
	}

	type idSession struct {
		reason         *string
		aal            int16
		amr            []string
		ua, ip         string
		keep, mfaWaits bool
		ended          bool
	}
	sessions := map[uuid.UUID]idSession{}
	rows, err = pool.Query(ctx, `SELECT id, end_reason, aal, amr, user_agent, ip, keep_signed_in, mfa_pending, ended_at IS NOT NULL FROM identity.sessions`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		var s idSession
		if err := rows.Scan(&id, &s.reason, &s.aal, &s.amr, &s.ua, &s.ip, &s.keep, &s.mfaWaits, &s.ended); err != nil {
			t.Fatal(err)
		}
		sessions[id] = s
	}
	rows.Close()
	if _, ok := sessions[refreshOnly]; ok || len(sessions) != 2 {
		t.Errorf("sessions copied: %d; a refresh-only one among them: %v", len(sessions), ok)
	}
	if l := sessions[live]; l.reason != nil || l.aal != 1 || !slices.Equal(l.amr, []string{"pwd"}) || l.ua != "Firefox" || !l.keep || l.mfaWaits || l.ended {
		t.Errorf("the live session = %+v", l)
	}
	if e := sessions[ended]; !e.ended || e.reason == nil || *e.reason != "ended_elsewhere" {
		t.Errorf("the ended session = %+v", e)
	}

	var n, empty, withIndex, actors int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE ip = '' AND user_agent = '' AND request_id = '' AND source = ''),
			count(*) FILTER (WHERE email_index = $1), count(*) FILTER (WHERE actor_user_id = $2 AND reason = 'ended_by_administrator')
		FROM identity.auth_events WHERE at = $3`, hash, ann, at).Scan(&n, &empty, &withIndex, &actors); err != nil || n != 3 || empty != 1 || withIndex != 1 || actors != 1 {
		t.Errorf("events: %d, %d without values, %d with Ann's index, %d by an actor; %v", n, empty, withIndex, actors, err)
	}

	// A browser signed in by its session cookie before the move is still signed in.
	ids, err := newIdentity(identitypg.New(pool), ppeidentity.NoLinks{}, nil, mustAccess(t, pool), nil, func(string) []byte { return hash }, testConfig(), time.UTC, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	p, err := ids.Resolve(ctx, raw)
	if err != nil || p.UserID != ann || p.SessionID != live {
		t.Errorf("the migrated cookie = %+v, %v", p, err)
	}
	var email *string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, ann).Scan(&email); err != nil || email == nil {
		t.Errorf("PPE's row keeps its email until 0080: %v, %v", email, err)
	}
	// Down gives users back what identity held and the copied sign-ins what
	// identity did to them, then up again. Since the deploy Ann and Bob have
	// swapped emails, which PPE's rows still hold the other way round: in
	// whichever order the down reaches them, one would clash with the other.
	bob := uuid.New()
	exec(`INSERT INTO users (id, email, name, language, created_at, updated_at, created_by_user_id, updated_by_user_id)
		VALUES ($1, 'bob@example.com', 'Bob', 'en', $3, $3, $2, $2)`, bob, ann, at)
	exec(`UPDATE users SET email = 'ann@example.com' WHERE id = $1`, ann)
	exec(`UPDATE identity.users SET email = 'bob@example.com' WHERE id = $1`, ann)
	exec(`INSERT INTO identity.users (id, email, name, locale, active, created_at, updated_at)
		VALUES ($1, 'ann@example.com', 'Bob', 'en', true, $2, $2)`, bob, at)
	rotated := sha256.Sum256([]byte("a-rotated-token"))
	exec(`UPDATE identity.sessions SET token_hash = $2 WHERE id = $1`, live, rotated[:])
	exec(`UPDATE identity.sessions SET ended_at = now(), end_reason = 'mfa_failed' WHERE id = $1`, live)
	// A copied sign-in identity ended and the upkeep deleted since.
	purged := uuid.New()
	purgedSum := sha256.Sum256([]byte("a-purged-token"))
	exec(`INSERT INTO user_sessions (id, user_id, seed, generation, rotated_at, keep_signed_in, created_at, authenticated_at,
			last_used_at, idle_expires_at, expires_at, user_agent, ip, token_hash)
		VALUES ($1, $2, 's', 1, $3, true, $3, $3, $3, $4, $4, 'Firefox', '203.0.113.4', $5)`, purged, ann, at, future, purgedSum[:])
	exec(down)
	var endReason *string
	var token []byte
	if err := pool.QueryRow(ctx, `SELECT end_reason, token_hash FROM user_sessions WHERE id = $1`, live).Scan(&endReason, &token); err != nil ||
		endReason == nil || *endReason != "signed_out" || !bytes.Equal(token, rotated[:]) {
		t.Errorf("after down, the session identity ended and rotated: reason %v, rotated %v, %v", endReason, bytes.Equal(token, rotated[:]), err)
	}
	if err := pool.QueryRow(ctx, `SELECT end_reason FROM user_sessions WHERE id = $1`, refreshOnly).Scan(&endReason); err != nil ||
		endReason == nil || *endReason != "signed_out" {
		t.Errorf("after down, the refresh-only session: reason %v, %v; want signed_out", endReason, err)
	}
	if err := pool.QueryRow(ctx, `SELECT end_reason FROM user_sessions WHERE id = $1`, purged).Scan(&endReason); err != nil ||
		endReason == nil || *endReason != "signed_out" {
		t.Errorf("after down, a session identity no longer holds: reason %v, %v; want signed_out", endReason, err)
	}
	var back string
	var bang string
	if err := pool.QueryRow(ctx, `SELECT (SELECT email FROM users WHERE id = $1), (SELECT password_hash FROM users WHERE id = $2)`, ann, sync).Scan(&back, &bang); err != nil || back != "bob@example.com" || bang != "!" {
		t.Errorf("after down: Ann's email %q, the sync user's hash %q, %v", back, bang, err)
	}
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, bob).Scan(&back); err != nil || back != "ann@example.com" {
		t.Errorf("after down: Bob, who has Ann's old email, has %q, %v", back, err)
	}
	exec(up)
	exec(db.Grants())
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM identity.users`).Scan(&n); err != nil || n != 4 {
		t.Errorf("after down and up: %d users, %v", n, err)
	}
}

// mustAccess is the foundation's access over pool, as the API builds it.
func mustAccess(t *testing.T, pool *pgxpool.Pool) *accessmod.Service {
	t.Helper()
	acc, err := role.NewAccess(pool, 12*time.Hour, kit.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	return acc
}
