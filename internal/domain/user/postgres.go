package user

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// PostgresRepository stores users in the users table (migration 0001); the
// roles each holds are grants in the foundation's access module (A12-2a,
// migration 0077), written through Grants in the user's transaction.
type PostgresRepository struct {
	pool   *pgxpool.Pool
	grants Grants
}

var _ Repository = (*PostgresRepository)(nil)

// Grants keeps users' roles: role.Grants, over access.
type Grants interface {
	// SetRoles makes roleIDs user's roles in tx, as actor (who may be user,
	// editing their own account). It refuses, with role's sentinels, an
	// unknown role, a role actor may not grant, and taking Administrator from
	// its last active holder.
	SetRoles(ctx context.Context, tx pgx.Tx, actor, user uuid.UUID, roleIDs []uuid.UUID) error
	// Bootstrap gives the first administrator their roles, as the system.
	Bootstrap(ctx context.Context, tx pgx.Tx, user uuid.UUID, roleIDs []uuid.UUID) error
	// KeepsGuard refuses (role.ErrLastGuardian) when user, about to stop
	// acting, is the last active Administrator.
	KeepsGuard(ctx context.Context, tx pgx.Tx, user uuid.UUID) error
}

// NewPostgresRepository is the user repository over pool, keeping roles with
// grants.
func NewPostgresRepository(pool *pgxpool.Pool, grants Grants) *PostgresRepository {
	return &PostgresRepository{pool: pool, grants: grants}
}

// userColumns reads a user with the roles they hold by a live tenant-wide
// grant, in id order.
const userColumns = `id, email, name, password_hash,
	coalesce((SELECT array_agg(g.role_id ORDER BY g.role_id::text) FROM access.grants g
		WHERE g.principal_kind = 'user' AND g.principal_id = users.id AND g.scope_type = 'tenant'
			AND (g.expires_at IS NULL OR g.expires_at > now())), '{}'),
	is_active, language,
	created_at, updated_at, deleted_at, created_by_user_id, updated_by_user_id, deleted_by_user_id`

// scanUser reads a row of userColumns, times in UTC; no row is ErrNotFound.
func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.RoleIDs, &u.IsActive, &u.Language,
		&u.CreatedAt, &u.UpdatedAt, &u.DeletedAt, &u.CreatedByUserID, &u.UpdatedByUserID, &u.DeletedByUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	// pgx returns timestamptz in the local zone; the service works in UTC.
	u.CreatedAt, u.UpdatedAt = u.CreatedAt.UTC(), u.UpdatedAt.UTC()
	if u.DeletedAt != nil {
		t := u.DeletedAt.UTC()
		u.DeletedAt = &t
	}
	return u, nil
}

// Create inserts the user, their roles and ev in one transaction.
func (r *PostgresRepository) Create(ctx context.Context, u User, ev audit.Event) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, name, password_hash, is_active, language,
				created_at, updated_at, created_by_user_id, updated_by_user_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			u.ID, u.Email, u.Name, u.PasswordHash, u.IsActive, u.Language,
			u.CreatedAt, u.UpdatedAt, u.CreatedByUserID, u.UpdatedByUserID); err != nil {
			return err
		}
		// A user attributed to themselves is the first administrator
		// (Service.Bootstrap): no one holds a role to give them yet.
		if u.CreatedByUserID == u.ID {
			if err := roleError(r.grants.Bootstrap(ctx, tx, u.ID, u.RoleIDs)); err != nil {
				return err
			}
		} else if err := r.setRoles(ctx, tx, u.CreatedByUserID, u.ID, u.RoleIDs); err != nil {
			return err
		}
		return audit.Insert(ctx, tx, ev)
	}))
}

// setRoles makes roleIDs user's roles in tx, as actor. access serialises
// the writes that could leave no active Administrator (its guard lock).
func (r *PostgresRepository) setRoles(ctx context.Context, tx pgx.Tx, actor, user uuid.UUID, roleIDs []uuid.UUID) error {
	if actor == uuid.Nil {
		return fieldError("actor", "is required")
	}
	return roleError(r.grants.SetRoles(ctx, tx, actor, user, roleIDs))
}

// sameIDs reports whether a and b hold the same ids, in any order.
func sameIDs(a, b []uuid.UUID) bool {
	if len(a) != len(b) {
		return false
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			return false
		}
	}
	return true
}

// keepGuard refuses, when there is a guard, to leave it with no active
// holder now that user stops acting (deactivated or deleted).
func (r *PostgresRepository) keepGuard(ctx context.Context, tx pgx.Tx, guard, user uuid.UUID) error {
	if guard == uuid.Nil {
		return nil
	}
	return roleError(r.grants.KeepsGuard(ctx, tx, user))
}

// roleError maps the role package's refusals onto this package's.
func roleError(err error) error {
	switch {
	case errors.Is(err, role.ErrLastGuardian):
		return ErrLastAdministrator
	case errors.Is(err, role.ErrUnknownRole):
		return fieldError("role_ids", "contains unknown role")
	case errors.Is(err, role.ErrNotPermitted):
		return ErrNotPermitted
	}
	return err
}

// Get reads the live user, or ErrNotFound.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (User, error) {
	return scanUser(r.pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1 AND deleted_at IS NULL`, id))
}

func (r *PostgresRepository) ByEmail(ctx context.Context, email string) (User, error) {
	// lower(email) = lower($1) matches users_email_live_idx.
	return scanUser(r.pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1) AND deleted_at IS NULL`, email))
}

// List reads every live user by name.
func (r *PostgresRepository) List(ctx context.Context) ([]User, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+userColumns+` FROM users WHERE deleted_at IS NULL ORDER BY lower(name), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Update writes the user, their roles and evs; a deactivated user must not be
// the guard's last active holder.
func (r *PostgresRepository) Update(ctx context.Context, u User, guard uuid.UUID, evs []audit.Event) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE users SET email = $2, name = $3, is_active = $4, updated_at = $5, updated_by_user_id = $6
			WHERE id = $1 AND deleted_at IS NULL`,
			u.ID, u.Email, u.Name, u.IsActive, u.UpdatedAt, u.UpdatedByUserID)
		if err := affectedOne(tag, err); err != nil {
			return err
		}
		// Roles unchanged (a name or email edit): access is left alone, so the
		// edit does not wait on its guard lock.
		var held []uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(role_id), '{}') FROM access.grants
			WHERE principal_kind = 'user' AND principal_id = $1 AND scope_type = 'tenant'
				AND (expires_at IS NULL OR expires_at > now())`, u.ID).Scan(&held); err != nil {
			return err
		}
		if !sameIDs(held, u.RoleIDs) {
			if err := r.setRoles(ctx, tx, u.UpdatedByUserID, u.ID, u.RoleIDs); err != nil {
				return err
			}
		}
		if !u.IsActive {
			if err := r.keepGuard(ctx, tx, guard, u.ID); err != nil {
				return err
			}
		}
		return audit.InsertAll(ctx, tx, evs)
	}))
}

// SetPasswordHash writes the hash and ev.
func (r *PostgresRepository) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string, at time.Time, by uuid.UUID, ev audit.Event) error {
	return r.writeOne(ctx, ev, `
		UPDATE users SET password_hash = $2, updated_at = $3, updated_by_user_id = $4
		WHERE id = $1 AND deleted_at IS NULL`, id, hash, at, by)
}

// SetLanguage writes the language and ev.
func (r *PostgresRepository) SetLanguage(ctx context.Context, id uuid.UUID, lang string, at time.Time, by uuid.UUID, ev audit.Event) error {
	return r.writeOne(ctx, ev, `
		UPDATE users SET language = $2, updated_at = $3, updated_by_user_id = $4
		WHERE id = $1 AND deleted_at IS NULL`, id, lang, at, by)
}

// writeOne runs an UPDATE of one live user and records ev with it.
func (r *PostgresRepository) writeOne(ctx context.Context, ev audit.Event, sql string, args ...any) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err := affectedOne(tag, err); err != nil {
			return err
		}
		return audit.Insert(ctx, tx, ev)
	}))
}

// Delete soft-deletes the user and writes ev; the user must not be the
// guard's last active holder. Their grants stay, counting for nothing.
func (r *PostgresRepository) Delete(ctx context.Context, id uuid.UUID, at time.Time, by uuid.UUID, guard uuid.UUID, ev audit.Event) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := r.keepGuard(ctx, tx, guard, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE users SET deleted_at = $2, deleted_by_user_id = $3, updated_at = $2, updated_by_user_id = $3
			WHERE id = $1 AND deleted_at IS NULL`, id, at, by)
		if err := affectedOne(tag, err); err != nil {
			return err
		}
		return audit.Insert(ctx, tx, ev)
	}))
}

// affectedOne is err translated, or ErrNotFound when the write changed no row.
func affectedOne(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// translate maps Postgres errors onto the domain's sentinels.
func translate(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505": // unique_violation: users_email_live_idx
		return ErrEmailTaken
	case "23503": // foreign_key_violation: an actor column names no user
		return ErrActorNotFound
	case "23514": // check_violation: the service validates first, so this is a bug
		return fmt.Errorf("%w: %s", ErrInvalid, pgErr.ConstraintName)
	}
	return err
}
