package qualification

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/topology"
)

// PostgresRepository stores cards in competence.person_tags and
// competence.person_cards (migration 0093). A person is People's: it reads
// employees only to know a person is live, as the shared kernel allows, and
// share-locks the row so a Merge Employees waits for a save and the other way
// round.
type PostgresRepository struct{ pool *pgxpool.Pool }

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository is the card repository over pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func live(ctx context.Context, q querier, employeeID uuid.UUID, lock string) error {
	var ok bool
	err := q.QueryRow(ctx, `SELECT deleted_at IS NULL FROM employees WHERE id = $1`+lock, employeeID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ok) {
		return ErrNotFound
	}
	return err
}

func read(ctx context.Context, q querier, employeeID uuid.UUID) (Card, error) {
	c := Card{EmployeeID: employeeID, Holdings: []topology.Holding{}}
	err := q.QueryRow(ctx, `SELECT topology_version, updated_at, updated_by_user_id FROM competence.person_cards
		WHERE employee_id = $1`, employeeID).Scan(&c.TopologyVersion, &c.UpdatedAt, &c.UpdatedByUserID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Card{}, err
	}
	rows, err := q.Query(ctx, `SELECT path, tag, coalesce(record::text, ''), coalesce(role, '') FROM competence.person_tags
		WHERE employee_id = $1 ORDER BY path, record NULLS FIRST, tag`, employeeID)
	if err != nil {
		return Card{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var h topology.Holding
		if err := rows.Scan(&h.Path, &h.Tag, &h.Record, &h.Role); err != nil {
			return Card{}, err
		}
		c.Holdings = append(c.Holdings, h)
	}
	return c, rows.Err()
}

// List is every live person's held tags, by person.
func (r *PostgresRepository) List(ctx context.Context) ([]Holdings, error) {
	rows, err := r.pool.Query(ctx, `SELECT t.employee_id, t.path, t.tag, coalesce(t.record::text, ''), coalesce(t.role, '')
		FROM competence.person_tags t JOIN employees e ON e.id = t.employee_id AND e.deleted_at IS NULL
		ORDER BY t.employee_id, t.path, t.record NULLS FIRST, t.tag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Holdings{}
	for rows.Next() {
		var id uuid.UUID
		var h topology.Holding
		if err := rows.Scan(&id, &h.Path, &h.Tag, &h.Record, &h.Role); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].EmployeeID != id {
			out = append(out, Holdings{EmployeeID: id, Holdings: []topology.Holding{}})
		}
		out[len(out)-1].Holdings = append(out[len(out)-1].Holdings, h)
	}
	return out, rows.Err()
}

// Get is a live person's card.
func (r *PostgresRepository) Get(ctx context.Context, employeeID uuid.UUID) (Card, error) {
	if err := live(ctx, r.pool, employeeID, ""); err != nil {
		return Card{}, err
	}
	return read(ctx, r.pool, employeeID)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Update writes a card's change: the rows removed, the rows added (a kept
// row keeps when it was added), the card row and the events.
func (r *PostgresRepository) Update(ctx context.Context, employeeID uuid.UUID, m Mutation) (Card, error) {
	var out Card
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := live(ctx, tx, employeeID, ` FOR SHARE`); err != nil {
			return err
		}
		// One save of a person's card at a time: their first has no row to lock.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('competence.card:' || $1::text, 0))`, employeeID); err != nil {
			return err
		}
		cur, err := read(ctx, tx, employeeID)
		if err != nil {
			return err
		}
		next, evs, err := m(cur)
		if err != nil {
			return err
		}
		added, removed := diff(cur.Holdings, next.Holdings)
		for _, h := range removed {
			if _, err := tx.Exec(ctx, `DELETE FROM competence.person_tags
				WHERE employee_id = $1 AND path = $2 AND tag = $3 AND record IS NOT DISTINCT FROM $4::uuid`,
				employeeID, h.Path, h.Tag, nullable(h.Record)); err != nil {
				return err
			}
		}
		for _, h := range added {
			if _, err := tx.Exec(ctx, `INSERT INTO competence.person_tags (employee_id, path, tag, record, role, added_at, added_by_user_id)
				VALUES ($1, $2, $3, $4::uuid, $5, $6, $7)`,
				employeeID, h.Path, h.Tag, nullable(h.Record), nullable(h.Role), next.UpdatedAt, next.UpdatedByUserID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO competence.person_cards (employee_id, topology_version, updated_at, updated_by_user_id)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (employee_id) DO UPDATE SET topology_version = EXCLUDED.topology_version,
				updated_at = EXCLUDED.updated_at, updated_by_user_id = EXCLUDED.updated_by_user_id`,
			employeeID, next.TopologyVersion, next.UpdatedAt, next.UpdatedByUserID); err != nil {
			return err
		}
		if err := audit.InsertAll(ctx, tx, evs); err != nil {
			return err
		}
		out = next
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName != "" &&
		(pgErr.ConstraintName == "person_tags_added_by_user_id_fkey" || pgErr.ConstraintName == "person_cards_updated_by_user_id_fkey") {
		return Card{}, ErrActorNotFound
	}
	return out, err
}
