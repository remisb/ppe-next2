package topology

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
)

// PostgresRepository stores the versions in competence.topology_versions
// (migration 0091; a trigger refuses changing or deleting a published one).
type PostgresRepository struct{ pool *pgxpool.Pool }

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository is the topology repository over pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const summaryColumns = `number, state, note, created_at, created_by_user_id, updated_at, updated_by_user_id,
	published_at, published_by_user_id`

func scanSummary(row pgx.Row, more ...any) (Summary, error) {
	var s Summary
	err := row.Scan(append([]any{&s.Number, &s.State, &s.Note, &s.CreatedAt, &s.CreatedByUserID, &s.UpdatedAt,
		&s.UpdatedByUserID, &s.PublishedAt, &s.PublishedByUserID}, more...)...)
	return s, err
}

func scanVersion(row pgx.Row) (Version, error) {
	var body []byte
	s, err := scanSummary(row, &body)
	if err != nil {
		return Version{}, err
	}
	t, err := Parse(body)
	if err != nil {
		return Version{}, fmt.Errorf("version %d: %w", s.Number, err)
	}
	return Version{Summary: s, Body: t}, nil
}

// Latest is the newest published version.
func (r *PostgresRepository) Latest(ctx context.Context) (Version, error) {
	v, err := scanVersion(r.pool.QueryRow(ctx, `SELECT `+summaryColumns+`, body
		FROM competence.topology_versions WHERE state = 'published' ORDER BY number DESC LIMIT 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, ErrNonePublished
	}
	return v, err
}

// List is every version, newest first.
func (r *PostgresRepository) List(ctx context.Context) ([]Summary, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+summaryColumns+` FROM competence.topology_versions ORDER BY number DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		s, err := scanSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Get is version n.
func (r *PostgresRepository) Get(ctx context.Context, n int) (Version, error) {
	v, err := scanVersion(r.pool.QueryRow(ctx, `SELECT `+summaryColumns+`, body
		FROM competence.topology_versions WHERE number = $1`, n))
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, ErrNotFound
	}
	return v, err
}

// Seed writes v when the table is empty.
func (r *PostgresRepository) Seed(ctx context.Context, v Version) (bool, error) {
	body, err := json.Marshal(v.Body)
	if err != nil {
		return false, err
	}
	tag, err := r.pool.Exec(ctx, `INSERT INTO competence.topology_versions
		(number, state, note, body, created_at, updated_at, published_at)
		SELECT $1, $2, $3, $4, $5, $5, $6
		WHERE NOT EXISTS (SELECT 1 FROM competence.topology_versions)
		ON CONFLICT DO NOTHING`, v.Number, v.State, v.Note, body, v.CreatedAt, v.PublishedAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Draft is the draft.
func (r *PostgresRepository) Draft(ctx context.Context) (Version, error) {
	v, err := scanVersion(r.pool.QueryRow(ctx, `SELECT `+summaryColumns+`, body
		FROM competence.topology_versions WHERE state = 'draft'`))
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, ErrNoDraft
	}
	return v, err
}

// StartDraft writes a draft unless there is one; two at once meet the
// unique index on the draft (or the number), and the second reads the first's.
func (r *PostgresRepository) StartDraft(ctx context.Context, start func(latest Version) Version) (Version, error) {
	if d, err := r.Draft(ctx); !errors.Is(err, ErrNoDraft) {
		return d, err
	}
	latest, err := r.Latest(ctx)
	if err != nil {
		return Version{}, err
	}
	v := start(latest)
	body, err := json.Marshal(v.Body)
	if err != nil {
		return Version{}, err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO competence.topology_versions
		(number, state, note, body, created_at, created_by_user_id, updated_at, updated_by_user_id)
		SELECT GREATEST($1, (SELECT coalesce(max(number), 0) + 1 FROM competence.topology_versions)), 'draft', '', $2, $3, $4, $5, $6`,
		v.Number, body, v.CreatedAt, v.CreatedByUserID, v.UpdatedAt, v.UpdatedByUserID)
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		// Another editor started it first.
	case err != nil:
		return Version{}, actorErr(err)
	}
	return r.Draft(ctx)
}

// UpdateDraft writes what m makes of the locked draft, with m's events.
func (r *PostgresRepository) UpdateDraft(ctx context.Context, m DraftMutation) (Version, error) {
	var out Version
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		cur, err := scanVersion(tx.QueryRow(ctx, `SELECT `+summaryColumns+`, body
			FROM competence.topology_versions WHERE state = 'draft' FOR UPDATE`))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoDraft
		}
		if err != nil {
			return err
		}
		latest, err := scanVersion(tx.QueryRow(ctx, `SELECT `+summaryColumns+`, body
			FROM competence.topology_versions WHERE state = 'published' ORDER BY number DESC LIMIT 1`))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNonePublished
		}
		if err != nil {
			return err
		}
		locks, err := readLocks(ctx, tx, cur.Number)
		if err != nil {
			return err
		}
		held := slices.Collect(maps.Keys(locks))
		next, evs, err := m(cur, latest, locks)
		if err != nil {
			return err
		}
		for _, item := range held {
			if _, ok := locks[item]; ok {
				continue
			}
			if _, err := tx.Exec(ctx, `DELETE FROM competence.topology_locks WHERE draft_number = $1 AND item = $2`, cur.Number, item); err != nil {
				return err
			}
		}
		// A published version has no draft left to lock.
		if next.State == Published {
			if _, err := tx.Exec(ctx, `DELETE FROM competence.topology_locks WHERE draft_number = $1`, cur.Number); err != nil {
				return err
			}
		}
		body, err := json.Marshal(next.Body)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE competence.topology_versions SET state = $2, body = $3,
			updated_at = $4, updated_by_user_id = $5, published_at = $6, published_by_user_id = $7
			WHERE number = $1`,
			cur.Number, next.State, body, next.UpdatedAt, next.UpdatedByUserID, next.PublishedAt, next.PublishedByUserID); err != nil {
			return err
		}
		if err := audit.InsertAll(ctx, tx, evs); err != nil {
			return err
		}
		out = next
		return nil
	})
	return out, actorErr(err)
}

// DeleteDraft deletes the locked draft with the events m makes.
func (r *PostgresRepository) DeleteDraft(ctx context.Context, m func(draft Version) ([]audit.Event, error)) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		cur, err := scanVersion(tx.QueryRow(ctx, `SELECT `+summaryColumns+`, body
			FROM competence.topology_versions WHERE state = 'draft' FOR UPDATE`))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoDraft
		}
		if err != nil {
			return err
		}
		evs, err := m(cur)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM competence.topology_versions WHERE number = $1`, cur.Number); err != nil {
			return err
		}
		return audit.InsertAll(ctx, tx, evs)
	})
	return actorErr(err)
}

const lockColumns = `item, lock_id, user_id, taken_at, renewed_at`

// readLocks are draft n's item locks, locked for the transaction.
func readLocks(ctx context.Context, tx pgx.Tx, n int) (Locks, error) {
	rows, err := tx.Query(ctx, `SELECT `+lockColumns+` FROM competence.topology_locks WHERE draft_number = $1 FOR UPDATE`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := Locks{}
	for rows.Next() {
		var l Lock
		if err := rows.Scan(&l.Item, &l.ID, &l.UserID, &l.TakenAt, &l.RenewedAt); err != nil {
			return nil, err
		}
		out[l.Item] = l
	}
	return out, rows.Err()
}

// Locks are the draft's item locks.
func (r *PostgresRepository) Locks(ctx context.Context) (Locks, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+lockColumns+` FROM competence.topology_locks l
		JOIN competence.topology_versions v ON v.number = l.draft_number AND v.state = 'draft'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := Locks{}
	for rows.Next() {
		var l Lock
		if err := rows.Scan(&l.Item, &l.ID, &l.UserID, &l.TakenAt, &l.RenewedAt); err != nil {
			return nil, err
		}
		out[l.Item] = l
	}
	return out, rows.Err()
}

// UpdateLocks writes what m makes of the draft's item locks, under the
// draft's row lock (so they serialise with Publish and Discard).
func (r *PostgresRepository) UpdateLocks(ctx context.Context, m LockMutation) (Locks, error) {
	var out Locks
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		cur, err := scanVersion(tx.QueryRow(ctx, `SELECT `+summaryColumns+`, body
			FROM competence.topology_versions WHERE state = 'draft' FOR UPDATE`))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoDraft
		}
		if err != nil {
			return err
		}
		locks, err := readLocks(ctx, tx, cur.Number)
		if err != nil {
			return err
		}
		put, del, evs, err := m(cur, locks)
		if err != nil {
			return err
		}
		for _, item := range del {
			if _, err := tx.Exec(ctx, `DELETE FROM competence.topology_locks WHERE draft_number = $1 AND item = $2`, cur.Number, item); err != nil {
				return err
			}
			delete(locks, item)
		}
		for _, l := range put {
			if _, err := tx.Exec(ctx, `INSERT INTO competence.topology_locks (draft_number, `+lockColumns+`)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (draft_number, item) DO UPDATE SET lock_id = EXCLUDED.lock_id, user_id = EXCLUDED.user_id,
					taken_at = EXCLUDED.taken_at, renewed_at = EXCLUDED.renewed_at`,
				cur.Number, l.Item, l.ID, l.UserID, l.TakenAt, l.RenewedAt); err != nil {
				return err
			}
			locks[l.Item] = l
		}
		if err := audit.InsertAll(ctx, tx, evs); err != nil {
			return err
		}
		out = locks
		return nil
	})
	return out, lockActorErr(actorErr(err))
}

// lockActorErr is ErrActorNotFound for a lock's holder the users key does not find.
func lockActorErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == "topology_locks_user_id_fkey" {
		return ErrActorNotFound
	}
	return err
}

// actorErr is ErrActorNotFound for an acting user an actor key does not find.
func actorErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" && strings.HasPrefix(pgErr.ConstraintName, "topology_versions_") &&
		strings.HasSuffix(pgErr.ConstraintName, "_user_id_fkey") {
		return ErrActorNotFound
	}
	return err
}
