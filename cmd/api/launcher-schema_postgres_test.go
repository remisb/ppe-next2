package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/applauncher"
	"github.com/remisb/applauncher/launcher"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// This site's migrations (0042 to 0068) and App Launcher's own
// (applauncher.Migrations) make the same schema launcher, but for the
// foreign keys to users that this site adds: the module's code, its error
// mapping by constraint name and its later migrations rely on it. The
// module's SQL runs in a transaction beside this site's schema, renamed for
// the moment, and is rolled back.
func TestPostgresLauncherSchemaIsTheModules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		site, err := launcherSchema(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER SCHEMA launcher RENAME TO launcher_site`); err != nil {
			return err
		}
		for _, name := range applauncher.Migrations() {
			sql, err := applauncher.SQL(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, sql); err != nil {
				t.Errorf("the module's %s: %v", name, err)
				return nil
			}
		}
		module, err := launcherSchema(ctx, tx)
		if err != nil {
			return err
		}
		if len(site) < 40 || len(module) < 40 {
			t.Errorf("read %d lines of this site's schema and %d of the module's", len(site), len(module))
		}
		usersKey := regexp.MustCompile(`FOREIGN KEY \(\w+\) REFERENCES (public\.)?users\(id\)`)
		site = slices.DeleteFunc(site, func(s string) bool { return usersKey.MatchString(s) })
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

// launcherSchema lists schema launcher's columns, constraints and indexes,
// one line each, sorted.
func launcherSchema(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT 'column ' || c.relname || '.' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod)
			|| CASE WHEN a.attnotnull THEN ' not null' ELSE '' END
			|| coalesce(' default ' || pg_get_expr(d.adbin, d.adrelid), '')
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE n.nspname = 'launcher' AND c.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped
			AND c.relname <> 'schema_migrations'
		UNION ALL
		SELECT 'constraint ' || c.relname || '.' || k.conname || ' ' || pg_get_constraintdef(k.oid)
		FROM pg_constraint k
		JOIN pg_class c ON c.oid = k.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'launcher' AND c.relname <> 'schema_migrations'
		UNION ALL
		SELECT 'index ' || pg_get_indexdef(i.indexrelid)
		FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'launcher' AND c.relname NOT LIKE 'schema_migrations%'`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for i, s := range out {
		out[i] = strings.ReplaceAll(s, "launcher_site.", "launcher.")
	}
	slices.Sort(out)
	return out, nil
}

// Manage apps and make new-app check a slug as the API does
// (@ppe/api-client's app-slugs.ts, the module's launcher.SlugPattern).
func TestWebClientKeepsTheSlugRule(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/api-client/src/app-slugs.ts")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`APP_SLUG_PATTERN = /(.+)/\n`).FindSubmatch(src)
	if pattern == nil || string(pattern[1]) != launcher.SlugPattern() {
		t.Errorf("app-slugs.ts's APP_SLUG_PATTERN is %q, the API's %q", pattern, launcher.SlugPattern())
	}
	list := regexp.MustCompile(`RESERVED_APP_SLUGS: readonly string\[\] = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no RESERVED_APP_SLUGS list in app-slugs.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if !slices.Equal(web, launcher.ReservedSlugs) {
		t.Errorf("app-slugs.ts reserves %v, the API %v", web, launcher.ReservedSlugs)
	}
}

// Migration 0074 (A11-4) rewrites every tile's audience from the keys before
// A11-1 to the catalogue's: in the audience's order, once each, and keeping a
// key it does not know; its down migration writes the old keys back. Both run
// twice. A database the code before A11-4 left (the down migration's) then
// holds nothing EnsureDefaults changes: no tile written, no event recorded.
func TestPostgresAudienceKeysMigration(t *testing.T) {
	api, pool := newPostgresAPI(t) // EnsureDefaults has run, with the catalogue's keys
	ctx := context.Background()
	admin, _ := api.userWith(t, role.KeyAdmin)

	// Every key before A11-1, in the catalogue's order.
	oldKeys := keysBeforeA11(t)
	var every []string
	for _, p := range role.Catalogue() {
		if old := oldKeys[p.Key]; old != "" {
			every = append(every, old)
		}
	}
	cases := map[string][]string{
		"aud-old":     {"sim_cards.read"},
		"aud-new":     {"asset.sim.read"},
		"aud-mix":     {"dashboard.overview", "asset.sim.read", "dashboard.manager"},
		"aud-both":    {"apps.manage", "launcher.app.admin", "users.read"},
		"aud-unknown": {"size.helper", "equipment.read", "vault.employment.read"},
		"aud-empty":   {},
		"aud-every":   every,
	}
	for slug, anyOf := range cases {
		// A copy of the Help tile, which no audience limits.
		if _, err := pool.Exec(ctx, `
			CREATE TEMP TABLE tile ON COMMIT DROP AS SELECT * FROM launcher.apps WHERE slug = 'help';
			UPDATE tile SET id = gen_random_uuid(), slug = '`+slug+`', position = position + 100000 + (SELECT count(*) FROM launcher.apps);
			INSERT INTO launcher.apps SELECT * FROM tile;`); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE launcher.apps SET any_of = $2 WHERE slug = $1`, slug, anyOf); err != nil {
			t.Fatal(err)
		}
	}
	// One an administrator changed, which must stay theirs.
	if _, err := pool.Exec(ctx, `UPDATE launcher.apps SET updated_by_user_id = $1 WHERE slug = 'aud-mix'`, admin.ID); err != nil {
		t.Fatal(err)
	}
	// Each case as 0074 must leave it, spelled out, the generic rule aside.
	want := map[string][]string{
		"aud-old":     {"asset.sim.read"},
		"aud-new":     {"asset.sim.read"},
		"aud-mix":     {"dashboard.overview.read", "asset.sim.read", "dashboard.manager.read"},
		"aud-both":    {"launcher.app.admin", "identity.user.read"},
		"aud-unknown": {"size.helper", "asset.equipment.read", "vault.employment.read"},
		"aud-empty":   {},
	}
	up, err := os.ReadFile("../../internal/db/migrations/0074_audience_keys.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("../../internal/db/migrations/0074_audience_keys.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	type state struct {
		anyOf     []string
		updatedAt time.Time
		updatedBy *uuid.UUID
	}
	read := func() map[string]state {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT slug, any_of, updated_at, updated_by_user_id FROM launcher.apps`)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]state{}
		for rows.Next() {
			var slug string
			var s state
			if err := rows.Scan(&slug, &s.anyOf, &s.updatedAt, &s.updatedBy); err != nil {
				t.Fatal(err)
			}
			out[slug] = s
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	events := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE event LIKE 'app.%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// rename maps each key by to, keeping the first of two that become one.
	rename := func(keys []string, to func(string) string) []string {
		out := []string{}
		for _, k := range keys {
			if k = to(k); !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
		return out
	}
	toNew := func(k string) string {
		for p, old := range oldKeys {
			if old == k {
				return string(p)
			}
		}
		return k
	}
	toOld := func(k string) string {
		if old := oldKeys[role.Permission(k)]; old != "" {
			return old
		}
		return k
	}

	written := read() // as the code since A11-4 writes them, the cases as staged
	for _, d := range launcherTiles {
		if want := launcherConfig.Known(d.AnyOf); !slices.Equal(written[d.Slug].anyOf, want) {
			t.Errorf("default %s stored %v, want %v", d.Slug, written[d.Slug].anyOf, want)
		}
	}
	for range 2 {
		if _, err := pool.Exec(ctx, string(down)); err != nil {
			t.Fatal(err)
		}
		before := read() // as the code before A11-4 left them
		for slug, s := range before {
			if want := rename(written[slug].anyOf, toOld); !slices.Equal(s.anyOf, want) {
				t.Errorf("%s: after down %v, want %v", slug, s.anyOf, want)
			}
		}
		if _, err := pool.Exec(ctx, string(up)); err != nil {
			t.Fatal(err)
		}
		after := read()
		if len(after) != len(before) {
			t.Fatalf("%d tiles after, %d before", len(after), len(before))
		}
		for slug, s := range after {
			if w := rename(before[slug].anyOf, toNew); !slices.Equal(s.anyOf, w) {
				t.Errorf("%s: after up %v, want %v", slug, s.anyOf, w)
			}
			if !s.updatedAt.Equal(before[slug].updatedAt) || (s.updatedBy == nil) != (before[slug].updatedBy == nil) ||
				s.updatedBy != nil && *s.updatedBy != *before[slug].updatedBy {
				t.Errorf("%s: the migration changed updated_at or updated_by_user_id", slug)
			}
		}
		if by := after["aud-mix"].updatedBy; by == nil || *by != admin.ID {
			t.Errorf("aud-mix: updated_by_user_id %v after up, want %s", by, admin.ID)
		}
		for slug, w := range want {
			if !slices.Equal(after[slug].anyOf, w) {
				t.Errorf("%s: after up %v, want %v", slug, after[slug].anyOf, w)
			}
		}
		if w := role.Strings(func() []role.Permission {
			var ps []role.Permission
			for _, p := range role.Catalogue() {
				if oldKeys[p.Key] != "" {
					ps = append(ps, p.Key)
				}
			}
			return ps
		}()); !slices.Equal(after["aud-every"].anyOf, w) {
			t.Errorf("a tile of every old key: after up %v, want %v", after["aud-every"].anyOf, w)
		}

		// The API starting on the migrated database changes no default tile.
		n := events()
		if err := launcher.NewPostgresRepository(pool, launcherConfig, launcherAudit{}).EnsureDefaults(ctx, launcherTiles); err != nil {
			t.Fatal(err)
		}
		if got := events(); got != n {
			t.Errorf("EnsureDefaults after 0074 recorded %d events", got-n)
		}
		for slug, s := range read() {
			if !s.updatedAt.Equal(after[slug].updatedAt) || !slices.Equal(s.anyOf, after[slug].anyOf) {
				t.Errorf("EnsureDefaults after 0074 wrote %s", slug)
			}
		}
	}

	// A save the API from before commits while 0074 waits for its row (the
	// deploy's window) is rewritten as saved, not overwritten by the audience
	// the migration read first.
	if _, err := pool.Exec(ctx, string(down)); err != nil {
		t.Fatal(err)
	}
	save, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = save.Rollback(ctx) }()
	if _, err := save.Exec(ctx, `UPDATE launcher.apps SET any_of = '{sim_cards.read,equipment.read}' WHERE slug = 'aud-old'`); err != nil {
		t.Fatal(err)
	}
	var saver int
	if err := save.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&saver); err != nil {
		t.Fatal(err)
	}
	migrated := make(chan error, 1)
	go func() {
		_, err := pool.Exec(ctx, string(up))
		migrated <- err
	}()
	for waited := 0; ; waited++ {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid))`, saver).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		if waited == 500 {
			t.Fatal("the migration never waited for the saved row")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := save.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-migrated; err != nil {
		t.Fatal(err)
	}
	if got, w := read()["aud-old"].anyOf, []string{"asset.sim.read", "asset.equipment.read"}; !slices.Equal(got, w) {
		t.Errorf("a save during 0074: %v, want %v", got, w)
	}
}

// Migrations 0075 (A11-5a) and 0076 (A11-5b) rewrite an old key an API from before still wrote
// into an audience during the deploy, as 0074 did: since then the registry
// knows no old key, and an audience of old keys alone would read as everyone's.
func TestPostgresLegacyKeysGoneFromAudiences(t *testing.T) {
	_, pool := newPostgresAPI(t)
	dbtest.OldRoleTables(t, pool, "../../internal/db/migrations") // 0075 and 0076 write role_permissions
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		CREATE TEMP TABLE tile ON COMMIT DROP AS SELECT * FROM launcher.apps WHERE slug = 'help';
		UPDATE tile SET id = gen_random_uuid(), slug = 'aud-straggler', position = position + 100000,
			any_of = '{sim_cards.read,asset.sim.read,dashboard.manager}';
		INSERT INTO launcher.apps SELECT * FROM tile;
		UPDATE tile SET id = gen_random_uuid(), slug = 'aud-old-only', position = position + 1,
			any_of = '{personnel.documents.manage}';
		INSERT INTO launcher.apps SELECT * FROM tile;`); err != nil {
		t.Fatal(err)
	}
	// Before 0075 the API's start-up names the tile of old keys alone, which
	// shows to everyone; after it, none.
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	if n := reportEmptiedAudiences(ctx, storedAudiences(pool), quiet); n != 1 {
		t.Errorf("before 0075: %d audiences of no known key, want 1", n)
	}
	// Up alone: down would make the vault's CHECK strict again in this
	// package's database.
	up, err := os.ReadFile("../../internal/db/migrations/0075_legacy_keys_gone.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(up)); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := pool.QueryRow(ctx, `SELECT any_of FROM launcher.apps WHERE slug = 'aud-straggler'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"asset.sim.read", "dashboard.manager.read"}; !slices.Equal(got, want) {
		t.Errorf("after 0075 %v, want %v", got, want)
	}
	if n := reportEmptiedAudiences(ctx, storedAudiences(pool), quiet); n != 0 {
		t.Errorf("after 0075: %d audiences of no known key, want none", n)
	}

	// 0076 (A11-5b) sweeps them again: one written after 0075 by the API
	// from before is rewritten too.
	if _, err := pool.Exec(ctx, `UPDATE launcher.apps SET any_of = '{personnel.documents.manage,vault.read}' WHERE slug = 'aud-old-only'`); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"0076_requires_gone.down.sql", "0076_requires_gone.up.sql"} {
		sql, err := os.ReadFile("../../internal/db/migrations/" + f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT any_of FROM launcher.apps WHERE slug = 'aud-old-only'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"personnel.document.write", "vault.document.read"}; !slices.Equal(got, want) {
		t.Errorf("after 0076 %v, want %v", got, want)
	}
}
