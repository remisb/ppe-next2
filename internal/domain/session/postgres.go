package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/security"
)

// PostgresRepository stores sessions in user_sessions (migration 0020).
type PostgresRepository struct {
	pool *pgxpool.Pool
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository is the session repository over pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// columns are the user_sessions columns scan reads, in its order.
const columns = `id, user_id, seed, generation, rotated_at, keep_signed_in, created_at,
	authenticated_at, last_used_at, idle_expires_at, expires_at, ended_at, end_reason, user_agent, ip, token_hash`

// scan reads a session row, times in UTC; no row is ErrNotFound.
func scan(row pgx.Row) (Session, error) {
	var s Session
	var reason *string
	err := row.Scan(&s.ID, &s.UserID, &s.Seed, &s.Generation, &s.RotatedAt, &s.KeepSignedIn, &s.CreatedAt,
		&s.AuthenticatedAt, &s.LastUsedAt, &s.IdleExpiresAt, &s.ExpiresAt, &s.EndedAt, &reason, &s.UserAgent, &s.IP, &s.TokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	// pgx returns timestamptz in the local zone; the service works in UTC.
	for _, t := range []*time.Time{&s.RotatedAt, &s.CreatedAt, &s.AuthenticatedAt, &s.LastUsedAt, &s.IdleExpiresAt, &s.ExpiresAt} {
		*t = t.UTC()
	}
	if s.EndedAt != nil {
		t := s.EndedAt.UTC()
		s.EndedAt = &t
	}
	if reason != nil {
		s.EndReason = *reason
	}
	return s, nil
}

// nullable is s, or NULL when it is empty (end_reason).
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Create inserts the session and its sign_in event, and stamps the user's
// last_sign_in_at, in one transaction.
func (r *PostgresRepository) Create(ctx context.Context, s Session, ev security.Event) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_sessions (`+columns+`)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
			s.ID, s.UserID, s.Seed, s.Generation, s.RotatedAt, s.KeepSignedIn, s.CreatedAt,
			s.AuthenticatedAt, s.LastUsedAt, s.IdleExpiresAt, s.ExpiresAt, s.EndedAt, nullable(s.EndReason), s.UserAgent, s.IP, s.TokenHash); err != nil {
			return err
		}
		if err := security.Insert(ctx, tx, ev); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE users SET last_sign_in_at = $2 WHERE id = $1`, s.UserID, s.CreatedAt)
		return err
	})
	return translate(err)
}

// Get reads session id, ended or not, or ErrNotFound.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (Session, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM user_sessions WHERE id = $1`, id))
}

// ByTokenHash reads the session whose session token hashes to hash, ended or
// not, or ErrNotFound.
func (r *PostgresRepository) ByTokenHash(ctx context.Context, hash []byte) (Session, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM user_sessions WHERE token_hash = $1`, hash))
}

// Update locks the session, calls m and writes its result and event.
func (r *PostgresRepository) Update(ctx context.Context, id uuid.UUID, m Mutation) (Session, error) {
	var out Session
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		cur, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM user_sessions WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		next, ev, err := m(cur)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE user_sessions SET generation = $2, rotated_at = $3, authenticated_at = $4,
				last_used_at = $5, idle_expires_at = $6, ended_at = $7, end_reason = $8, user_agent = $9, ip = $10,
				token_hash = $11
			WHERE id = $1`,
			id, next.Generation, next.RotatedAt, next.AuthenticatedAt, next.LastUsedAt, next.IdleExpiresAt,
			next.EndedAt, nullable(next.EndReason), next.UserAgent, next.IP, next.TokenHash); err != nil {
			return err
		}
		if ev != nil {
			if err := security.Insert(ctx, tx, *ev); err != nil {
				return err
			}
		}
		out = next
		return nil
	})
	return out, translate(err)
}

// ListLive reads userID's sessions neither ended nor past either limit at now.
func (r *PostgresRepository) ListLive(ctx context.Context, userID uuid.UUID, now time.Time) ([]Session, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM user_sessions
		WHERE user_id = $1 AND ended_at IS NULL AND expires_at > $2 AND idle_expires_at > $2
		ORDER BY last_used_at DESC, id`, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Session, 0)
	for rows.Next() {
		s, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// EndAll ends the sessions in one UPDATE and inserts an event for each it
// ended, in one transaction.
func (r *PostgresRepository) EndAll(ctx context.Context, userID, keep uuid.UUID, at time.Time, reason string, record func(Session) security.Event) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE user_sessions SET ended_at = $3, end_reason = $4
			WHERE user_id = $1 AND id <> $2 AND ended_at IS NULL
			RETURNING `+columns, userID, keep, at, reason)
		if err != nil {
			return err
		}
		ended, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Session, error) { return scan(row) })
		if err != nil {
			return err
		}
		for _, s := range ended {
			if err := security.Insert(ctx, tx, record(s)); err != nil {
				return err
			}
		}
		return nil
	})
	return translate(err)
}

// Prune deletes userID's sessions ended, or past either limit, before before.
func (r *PostgresRepository) Prune(ctx context.Context, userID uuid.UUID, before time.Time) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM user_sessions
		WHERE user_id = $1 AND (ended_at < $2 OR expires_at < $2 OR idle_expires_at < $2)`, userID, before)
	return translate(err)
}

// translate maps Postgres errors onto the domain's sentinels.
func translate(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23503": // foreign_key_violation: user_id names no user
		return fieldError("user_id", "names no user")
	case "23514": // check_violation: the service validates first, so this is a bug
		return fmt.Errorf("%w: %s", ErrInvalid, pgErr.ConstraintName)
	}
	return err
}
