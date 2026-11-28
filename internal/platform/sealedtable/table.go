// Package sealedtable reads and writes a table of sealed values keyed by a
// UUID as sealbox.Rewrap needs it: the one implementation behind api -rewrap
// for every such table. Each domain gives its two statements; the table and
// its columns stay the domain's.
package sealedtable

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// Table is a sealbox.Rewrapper over pool.
type Table struct {
	Pool *pgxpool.Pool
	// SelectSQL lists one page: $1 the current key id (rows under another),
	// $2 the id to start after, $3 the page size; it returns id, sealed value
	// and key id, in id order.
	SelectSQL string
	// ReplaceSQL writes $2 (the value) and $3 (its key id) in place of row $1's
	// value only while it is still $4, and returns whether it wrote.
	ReplaceSQL string
}

var _ sealbox.Rewrapper = Table{}

// NotUnder is sealbox.Rewrapper's: one page after the id after.
func (t Table) NotUnder(ctx context.Context, keyID int16, after string, limit int) ([]sealbox.Sealed, error) {
	from := uuid.Nil
	if after != "" {
		var err error
		if from, err = uuid.Parse(after); err != nil {
			return nil, err
		}
	}
	rows, err := t.Pool.Query(ctx, t.SelectSQL, keyID, from, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sealbox.Sealed
	for rows.Next() {
		var id uuid.UUID
		var v sealbox.Sealed
		if err := rows.Scan(&id, &v.Sealed, &v.KeyID); err != nil {
			return nil, err
		}
		v.ID = id.String()
		out = append(out, v)
	}
	return out, rows.Err()
}

// Replace is sealbox.Rewrapper's: compare-and-swap of one row's value.
func (t Table) Replace(ctx context.Context, next sealbox.Sealed, old []byte) (bool, error) {
	id, err := uuid.Parse(next.ID)
	if err != nil {
		return false, err
	}
	var wrote bool
	err = t.Pool.QueryRow(ctx, t.ReplaceSQL, id, next.Sealed, next.KeyID, old).Scan(&wrote)
	return wrote, err
}
