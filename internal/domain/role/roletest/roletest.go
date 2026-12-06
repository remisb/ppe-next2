// Package roletest is fixtures for tests over the roles in the foundation's
// access module (A12-2a): emptying them, and giving roles straight in its
// tables. Never imported by the API: role.Service and role.Grants give
// roles through access.Service, with its checks.
package roletest

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

// Reset empties roles and grants and puts the built-ins back, for Postgres
// tests that empty users (TRUNCATE users does not reach access's tables,
// which have no keys to it).
func Reset(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `TRUNCATE access.grants, access.role_actions, access.roles, access.versions`); err != nil {
		return err
	}
	acc, err := role.NewAccess(pool, 12*time.Hour, kit.SystemClock())
	if err != nil {
		return err
	}
	return role.EnsureBuiltins(ctx, acc)
}

// Execer is a pool, a connection or a transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// SeedGrants gives user roleIDs straight in access's tables, bumping their
// access version as access.Service does, so a running API sees the change at
// once.
func SeedGrants(ctx context.Context, db Execer, user uuid.UUID, roleIDs ...uuid.UUID) error {
	if _, err := db.Exec(ctx, `
		INSERT INTO access.grants (id, principal_kind, principal_id, role_id, scope_type, scope_id, granted_at)
		SELECT gen_random_uuid(), 'user', $1, r, 'tenant', '00000000-0000-0000-0000-000000000001', now()
		FROM unnest($2::uuid[]) r
		ON CONFLICT DO NOTHING`, user, roleIDs); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		INSERT INTO access.versions (principal_kind, principal_id, version) VALUES ('user', $1, 1)
		ON CONFLICT (principal_kind, principal_id) DO UPDATE SET version = access.versions.version + 1`, user)
	return err
}
