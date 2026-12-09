package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/links/linkspg"
	"github.com/remisb/foundation/migrate"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
)

// This site's migration 0082 and the foundation's links module (linkspg's
// migration set) make the same schema links, which the module's code reads
// and writes. The module's SQL runs in a transaction beside this site's
// schema, renamed for the moment, and is rolled back (as identity's, A12-4b).
func TestPostgresLinksSchemaIsTheModules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	reg, err := kit.NewRegistry(linkspg.Module{})
	if err != nil {
		t.Fatal(err)
	}
	var files []migrate.File
	for _, set := range reg.MigrationSets() {
		if set.Schema == "links" {
			if files, err = migrate.Files(set); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(files) < 1 {
		t.Fatalf("the registry has %d migrations for schema links", len(files))
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		site, err := schemaLines(ctx, tx, "links", "links_site")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER SCHEMA links RENAME TO links_site; CREATE SCHEMA links`); err != nil {
			return err
		}
		for _, f := range files {
			if _, err := tx.Exec(ctx, f.SQL); err != nil {
				t.Errorf("the module's %s: %v", f.Name, err)
				return nil
			}
		}
		module, err := schemaLines(ctx, tx, "links", "links_site")
		if err != nil {
			return err
		}
		if len(site) < 10 || len(module) < 10 {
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
