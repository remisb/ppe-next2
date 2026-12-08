package security

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
)

// PostgresStore reads the security log, the sign-ins and the users the
// foundation's identity module keeps since A12-4b (migration 0079: its
// auth_events, sessions and users), with PPE's names and access's roles, for
// the Security screen. identity writes the log; PPE only reads and purges it.
type PostgresStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PostgresStore)(nil)

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

// List reads a page of q's events, newest first, with the account's and the
// actor's current names.
func (s *PostgresStore) List(ctx context.Context, q Query) ([]Entry, error) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q.Kind != "" {
		where = append(where, "e.kind = "+arg(string(q.Kind)))
	}
	if q.UserID != nil {
		where = append(where, "e.user_id = "+arg(*q.UserID))
	}
	if q.From != nil {
		where = append(where, "e.at >= "+arg(*q.From))
	}
	if q.To != nil {
		where = append(where, "e.at < "+arg(*q.To))
	}
	if q.After != nil {
		// Row comparison matches identity's auth_events_at_idx (at, id).
		where = append(where, "(e.at, e.id) < ("+arg(q.After.At)+", "+arg(q.After.ID)+")")
	}
	// identity stores no value as '': the screen reads null, as before.
	sql := `SELECT e.id, e.at, e.kind, NULLIF(e.reason, ''), e.user_id, u.name, iu.email, e.email_index,
			e.actor_user_id, a.name, e.session_id, NULLIF(e.ip, ''), NULLIF(e.user_agent, ''), NULLIF(e.request_id, ''),
			NULLIF(e.source, '')
		FROM identity.auth_events e
		LEFT JOIN users u ON u.id = e.user_id
		LEFT JOIN identity.users iu ON iu.id = e.user_id
		LEFT JOIN users a ON a.id = e.actor_user_id`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += " ORDER BY e.at DESC, e.id DESC LIMIT " + arg(q.Limit)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		var e Entry
		var kind string
		var source *string
		var hash []byte
		if err := row.Scan(&e.ID, &e.OccurredAt, &kind, &e.Reason, &e.UserID, &e.UserName, &e.UserEmail, &hash,
			&e.ActorID, &e.ActorName, &e.SessionID, &e.IP, &e.UserAgent, &e.RequestID, &source); err != nil {
			return Entry{}, err
		}
		e.OccurredAt = e.OccurredAt.UTC()
		e.Kind = Kind(kind)
		if source != nil {
			src := audit.Source(*source)
			e.Source = &src
		}
		if len(hash) >= 4 {
			ref := hex.EncodeToString(hash[:4])
			e.EmailRef = &ref
		}
		return e, nil
	})
}

// LiveSessions reads every live user's live sessions, last used first.
func (s *PostgresStore) LiveSessions(ctx context.Context, now time.Time) ([]LiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT s.id, s.user_id, u.name, iu.email, s.keep_signed_in, s.created_at, s.last_used_at,
			least(s.expires_at, s.idle_expires_at), s.user_agent, s.ip
		FROM identity.sessions s
		JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL
		JOIN identity.users iu ON iu.id = s.user_id
		WHERE `+liveSession+`
		ORDER BY s.last_used_at DESC, s.id`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LiveSession, error) {
		var l LiveSession
		err := row.Scan(&l.ID, &l.UserID, &l.UserName, &l.UserEmail, &l.KeepSignedIn, &l.CreatedAt, &l.LastUsedAt,
			&l.ExpiresAt, &l.UserAgent, &l.IP)
		l.CreatedAt, l.LastUsedAt, l.ExpiresAt = l.CreatedAt.UTC(), l.LastUsedAt.UTC(), l.ExpiresAt.UTC()
		return l, err
	})
}

// liveSession is an identity.sessions row s live at $1: not ended, expired
// nor waiting for a second factor.
const liveSession = `s.ended_at IS NULL AND NOT s.mfa_pending AND s.expires_at > $1 AND s.idle_expires_at > $1`

// Review reads every live user with their roles and permissions, the roles
// no live user holds, and the latest review.
func (s *PostgresStore) Review(ctx context.Context, now time.Time) (ReviewData, error) {
	var out ReviewData
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.name, iu.email, iu.active, u.created_at, iu.last_sign_in_at,
			(SELECT count(*) FROM identity.sessions s WHERE s.user_id = u.id AND `+liveSession+`),
			coalesce((SELECT array_agg(r.id ORDER BY r.key NULLS LAST, r.name) FROM access.grants g
				JOIN access.roles r ON r.id = g.role_id
				WHERE g.principal_kind = 'user' AND g.principal_id = u.id AND g.scope_type = 'tenant'
					AND (g.expires_at IS NULL OR g.expires_at > $1)), '{}'),
			coalesce((SELECT array_agg(DISTINCT ra.action ORDER BY ra.action) FROM access.grants g
				JOIN access.role_actions ra ON ra.role_id = g.role_id
				WHERE g.principal_kind = 'user' AND g.principal_id = u.id AND g.scope_type = 'tenant'
					AND (g.expires_at IS NULL OR g.expires_at > $1)), '{}')
		FROM users u JOIN identity.users iu ON iu.id = u.id
		WHERE u.deleted_at IS NULL
		ORDER BY lower(u.name), u.id`, now)
	if err != nil {
		return out, err
	}
	type userRow struct {
		ReviewUser
		roleIDs []uuid.UUID
	}
	users, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (userRow, error) {
		var u userRow
		err := row.Scan(&u.ID, &u.Name, &u.Email, &u.IsActive, &u.CreatedAt, &u.LastSignInAt, &u.LiveSessions,
			&u.roleIDs, &u.Permissions)
		u.CreatedAt = u.CreatedAt.UTC()
		if u.LastSignInAt != nil {
			t := u.LastSignInAt.UTC()
			u.LastSignInAt = &t
		}
		return u, err
	})
	if err != nil {
		return out, err
	}

	rows, err = s.pool.Query(ctx, `
		SELECT r.id, r.key, r.name, EXISTS (
			SELECT 1 FROM access.grants g JOIN users u ON u.id = g.principal_id AND u.deleted_at IS NULL
			WHERE g.role_id = r.id AND g.principal_kind = 'user' AND g.scope_type = 'tenant'
				AND (g.expires_at IS NULL OR g.expires_at > $1))
		FROM access.roles r
		ORDER BY r.key NULLS LAST, lower(r.name)`, now)
	if err != nil {
		return out, err
	}
	roles := map[uuid.UUID]ReviewRole{}
	err = func() error {
		defer rows.Close()
		for rows.Next() {
			var r ReviewRole
			var held bool
			if err := rows.Scan(&r.ID, &r.Key, &r.Name, &held); err != nil {
				return err
			}
			roles[r.ID] = r
			if !held {
				out.UnusedRoles = append(out.UnusedRoles, r)
			}
		}
		return rows.Err()
	}()
	if err != nil {
		return out, err
	}
	for _, u := range users {
		u.Roles = make([]ReviewRole, 0, len(u.roleIDs))
		for _, id := range u.roleIDs {
			if r, ok := roles[id]; ok {
				u.Roles = append(u.Roles, r)
			}
		}
		out.Users = append(out.Users, u.ReviewUser)
	}

	var last LastReview
	err = s.pool.QueryRow(ctx, `
		SELECT a.id, a.occurred_at, a.actor_user_id, u.name
		FROM audit_events a LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.event = $1
		ORDER BY a.occurred_at DESC, a.id DESC LIMIT 1`, EventAccessReviewCompleted).
		Scan(&last.EventID, &last.At, &last.ByID, &last.ByName)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return out, err
	default:
		last.At = last.At.UTC()
		out.LastReview = &last
	}
	return out, nil
}

// Summary counts the Overview's figures in one query. A sign-in with a second
// factor writes two sign_in events, the password's (mfa_pending) and the
// code's: the second alone counts, and a wrong code is a failure (A12-5b).
func (s *PostgresStore) Summary(ctx context.Context, now, dayStart time.Time) (Summary, error) {
	var out Summary
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM identity.auth_events WHERE kind = 'refresh_reused' AND at > $2),
			(SELECT count(*) FROM identity.auth_events WHERE kind IN ('sign_in_failed', 'mfa_failed', 'reauth_failed', 'password_failed') AND at > $3),
			coalesce((SELECT max(n) FROM (SELECT count(*) AS n FROM identity.auth_events
				WHERE kind IN ('sign_in_failed', 'reauth_failed', 'password_failed') AND at > $3 AND email_index IS NOT NULL
				GROUP BY email_index) per), 0),
			(SELECT count(*) FROM identity.auth_events WHERE kind = 'sign_in' AND reason <> 'mfa_pending' AND at >= $4),
			(SELECT count(*) FROM identity.auth_events WHERE kind IN ('sign_in_failed', 'mfa_failed') AND at >= $4),
			(SELECT count(DISTINCT s.user_id) FROM identity.sessions s JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL
				WHERE `+liveSession+`),
			(SELECT count(*) FROM identity.sessions s JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL
				WHERE `+liveSession+`),
			(SELECT max(occurred_at) FROM audit_events WHERE event = $5)`,
		now, now.Add(-CopiedWithin), now.Add(-time.Hour), dayStart, EventAccessReviewCompleted).
		Scan(&out.CopiedSignIns, &out.FailedLastHour, &out.MostAtOneAccount, &out.SignInsToday, &out.FailedToday,
			&out.SignedIn, &out.Devices, &out.LastReview)
	if out.LastReview != nil {
		t := out.LastReview.UTC()
		out.LastReview = &t
	}
	return out, err
}

// Reviewed inserts the audit event on its own.
func (s *PostgresStore) Reviewed(ctx context.Context, ev audit.Event) error {
	return audit.Insert(ctx, s.pool, ev)
}

// purgeLock is the advisory lock the purge holds, so only one API instance
// purges at a time.
const purgeLock = "ppe.purge_auth_events"

// keepEnded is how long ended and expired sign-ins stay in
// identity.sessions: PPE's own sessions were deleted after it too.
const keepEnded = 30 * 24 * time.Hour

// Purge deletes the events before before through identity's
// purge_auth_events, and identity's sign-ins that ended or expired over
// keepEnded ago (an app token still naming one keeps it), unless another
// instance holds purgeLock (then 0). It returns how many events it deleted.
func (s *PostgresStore) Purge(ctx context.Context, before time.Time) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var got bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext($1))`, purgeLock).Scan(&got); err != nil || !got {
			return err
		}
		// The API's role cannot DELETE here: identity.purge_auth_events
		// (migration 0079) runs as the owner and refuses rows younger than 30
		// days.
		if err := tx.QueryRow(ctx, `SELECT identity.purge_auth_events($1)`, before).Scan(&n); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM identity.sessions s
			WHERE (s.ended_at < $1 OR s.expires_at < $1)
				AND NOT EXISTS (SELECT 1 FROM identity.app_tokens a WHERE a.session_id = s.id)`, time.Now().Add(-keepEnded))
		return err
	})
	return n, err
}
