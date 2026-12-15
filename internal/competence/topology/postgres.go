package topology

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
