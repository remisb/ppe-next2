package main

import (
	"context"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/launcher/launcherpg"
	"github.com/remisb/foundation/migrate"

	"github.com/remisb/ppe-next2/internal/db"
	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// This site's migration 0083 and the foundation's launcher module
// (launcherpg's migration set) make the same schema launcher, but for the
// foreign keys to users that this site adds: the module's code reads and
// writes it. The module's SQL runs in a transaction beside this site's
// schema, renamed for the moment, and is rolled back.
func TestPostgresLauncherSchemaIsTheModules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	reg, err := kit.NewRegistry(launcherpg.Module{})
	if err != nil {
		t.Fatal(err)
	}
	var files []migrate.File
	for _, set := range reg.MigrationSets() {
		if set.Schema == "launcher" {
			if files, err = migrate.Files(set); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(files) < 2 {
		t.Fatalf("the registry has %d migrations for schema launcher", len(files))
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		site, err := schemaLines(ctx, tx, "launcher", "launcher_site")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER SCHEMA launcher RENAME TO launcher_site; CREATE SCHEMA launcher`); err != nil {
			return err
		}
		for _, f := range files {
			if _, err := tx.Exec(ctx, f.SQL); err != nil {
				t.Errorf("the module's %s: %v", f.Name, err)
				return nil
			}
		}
		module, err := schemaLines(ctx, tx, "launcher", "launcher_site")
		if err != nil {
			return err
		}
		if len(site) < 40 || len(module) < 40 {
			t.Errorf("read %d lines of this site's schema and %d of the module's", len(site), len(module))
		}
		usersKey := regexp.MustCompile(`FOREIGN KEY \(\w+\) REFERENCES (public\.)?users\(id\)`)
		keys := 0
		site = slices.DeleteFunc(site, func(s string) bool {
			if usersKey.MatchString(s) {
				keys++
				return true
			}
			return false
		})
		if keys != 6 {
			t.Errorf("this site's schema has %d foreign keys to users, want 6", keys)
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

// Migration 0083 carries the tiles, pins and feedback over from
// applauncher's schema and back: its down migration (a rollback) makes
// 0068's shape with a published app opening /apps/<slug>/ again, and up
// again makes it published, an administrator's edits kept; published
// versions are not carried over. Both run in a transaction, rolled back.
func TestPostgresLauncherMigrationCarriesTheTiles(t *testing.T) {
	api, pool := newPostgresAPI(t)
	ctx := context.Background()
	admin, _ := api.userWith(t, role.KeyAdmin)
	_, manager := api.userWith(t, role.KeyManager)
	if rec := api.do(t, "PUT", "/api/v1/launcher/pins", manager, map[string]any{"slugs": []string{"orders"}}); rec.Code != 200 {
		t.Fatalf("pins = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", "/api/v1/launcher/feedback", manager, map[string]any{"app": "workwear", "rating": "works", "text": "Fine", "device": "phone", "language": "lt"}); rec.Code != 201 {
		t.Fatalf("feedback = %d %s", rec.Code, rec.Body)
	}
	// An administrator changed Scan SIMs (as in production).
	if _, err := pool.Exec(ctx, `UPDATE launcher.apps SET updated_by = $1, any_of = '{asset.sim.read}' WHERE slug = 'sim-scan'`, admin.ID); err != nil {
		t.Fatal(err)
	}
	up, err := db.UpSQL("0083_launcher_module.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile("../../internal/db/migrations/0083_launcher_module.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	type tile struct {
		Slug, Tier, Href string
		AnyOf            []string
		By               *uuid.UUID
	}
	before := map[string]tile{}
	read := func(tx pgx.Tx, by string) map[string]tile {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT slug, tier, href, any_of, `+by+` FROM launcher.apps`)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]tile{}
		for rows.Next() {
			var x tile
			if err := rows.Scan(&x.Slug, &x.Tier, &x.Href, &x.AnyOf, &x.By); err != nil {
				t.Fatal(err)
			}
			out[x.Slug] = x
		}
		return out
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		before = read(tx, "updated_by")
		if _, err := tx.Exec(ctx, string(down)); err != nil {
			t.Fatalf("down: %v", err)
		}
		old := read(tx, "updated_by_user_id")
		if s := old["sim-scan"]; s.Tier != "here" || s.Href != "/apps/sim-scan/" || s.By == nil || *s.By != admin.ID || !slices.Equal(s.AnyOf, []string{"asset.sim.read"}) {
			t.Errorf("Scan SIMs after down = %+v", s)
		}
		if len(old) != len(before) {
			t.Errorf("%d tiles after down, %d before", len(old), len(before))
		}
		var pins, feedback int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM launcher.pins), (SELECT count(*) FROM launcher.feedback WHERE version IS NULL)`).Scan(&pins, &feedback); err != nil || pins != 1 || feedback != 1 {
			t.Errorf("after down: %d pins, %d feedback, %v", pins, feedback, err)
		}
		if _, err := tx.Exec(ctx, up); err != nil {
			t.Fatalf("up: %v", err)
		}
		after := read(tx, "updated_by")
		for slug, b := range before {
			a := after[slug]
			if a.Tier != b.Tier || a.Href != b.Href || !slices.Equal(a.AnyOf, b.AnyOf) || (a.By == nil) != (b.By == nil) {
				t.Errorf("%s: %+v after down and up, %+v before", slug, a, b)
			}
		}
		for _, slug := range []string{"docs-import", "docs-scan"} {
			if after[slug].Tier != "published" || after[slug].Href != "" {
				t.Errorf("%s after up = %+v", slug, after[slug])
			}
		}
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM launcher.pins), (SELECT count(*) FROM launcher.feedback WHERE version = '' AND text = 'Fine')`).Scan(&pins, &feedback); err != nil || pins != 1 || feedback != 1 {
			t.Errorf("after up: %d pins, %d feedback, %v", pins, feedback, err)
		}
		return pgx.ErrTxClosed // roll back
	})
	if err != nil && err != pgx.ErrTxClosed {
		t.Fatal(err)
	}
}
