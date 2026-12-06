package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/migrate"

	"github.com/remisb/ppe-next2/internal/db/dbtest"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// This site's migration 0077 and the foundation's access module
// (accesspg's migration set) make the same schema access: the module's code
// and its error mapping by constraint name rely on it. The module's SQL runs
// in a transaction beside this site's schema, renamed for the moment, and is
// rolled back.
func TestPostgresAccessSchemaIsTheModules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reg, err := role.Registry()
	if err != nil {
		t.Fatal(err)
	}
	var files []migrate.File
	for _, set := range reg.MigrationSets() {
		if set.Schema == "access" {
			if files, err = migrate.Files(set); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("the registry has no migrations for schema access")
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		site, err := schemaLines(ctx, tx, "access", "access_site")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER SCHEMA access RENAME TO access_site; CREATE SCHEMA access`); err != nil {
			return err
		}
		for _, f := range files {
			if _, err := tx.Exec(ctx, f.SQL); err != nil {
				t.Errorf("the module's %s: %v", f.Name, err)
				return nil
			}
		}
		module, err := schemaLines(ctx, tx, "access", "access_site")
		if err != nil {
			return err
		}
		if len(site) < 15 || len(module) < 15 {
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

// schemaLines lists schema's columns, constraints and indexes, one line
// each, sorted, with renamed (the schema's name while renamed) read as
// schema.
func schemaLines(ctx context.Context, tx pgx.Tx, schema, renamed string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT 'column ' || c.relname || '.' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod)
			|| CASE WHEN a.attnotnull THEN ' not null' ELSE '' END
			|| coalesce(' default ' || pg_get_expr(d.adbin, d.adrelid), '')
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE n.nspname = $1 AND c.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped
			AND c.relname <> 'schema_migrations'
		UNION ALL
		SELECT 'constraint ' || c.relname || '.' || k.conname || ' ' || pg_get_constraintdef(k.oid)
		FROM pg_constraint k
		JOIN pg_class c ON c.oid = k.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname <> 'schema_migrations'
		UNION ALL
		SELECT 'index ' || pg_get_indexdef(i.indexrelid)
		FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname NOT LIKE 'schema_migrations%'`, schema)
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
