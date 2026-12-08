package identitykeys

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// TOTPColumns are identity.totp's sealed columns: the confirmed
// authenticator's secret and the one being set up.
var TOTPColumns = []string{"sealed", "pending_sealed"}

// TOTPRewrapper is one of identity.totp's sealed columns (TOTPColumns) as
// sealbox.Rewrap reads and writes it (-rewrap mfa): each value's id is its
// user's, its key id the two bytes Seal put before it.
func TOTPRewrapper(pool *pgxpool.Pool, column string) (sealbox.Rewrapper, error) {
	switch column {
	case "sealed", "pending_sealed":
		return totpColumn{pool: pool, column: column}, nil
	}
	return nil, fmt.Errorf("identitykeys: identity.totp has no sealed column %q", column)
}

// TOTPRewrapContext is what -rewrap mfa opens and seals a value of user id
// under: TOTPContext of the user's id as bytes, as identity passed it.
func TOTPRewrapContext(id string) []byte {
	u, err := uuid.Parse(id)
	if err != nil {
		return nil // opens nothing: counted as not opened
	}
	return TOTPContext(u[:])
}

type totpColumn struct {
	pool   *pgxpool.Pool
	column string // one of TOTPColumns: never from input
}

func (t totpColumn) NotUnder(ctx context.Context, keyID int16, after string, limit int) ([]sealbox.Sealed, error) {
	start := uuid.Nil
	if after != "" {
		var err error
		if start, err = uuid.Parse(after); err != nil {
			return nil, err
		}
	}
	//nolint:gosec // the column is one of TOTPColumns
	q := fmt.Sprintf(`SELECT user_id, %[1]s FROM identity.totp
		WHERE %[1]s IS NOT NULL AND substring(%[1]s FROM 1 FOR 2) <> $1 AND user_id > $2
		ORDER BY user_id LIMIT $3`, t.column)
	rows, err := t.pool.Query(ctx, q, Prefix(keyID, nil), start, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sealbox.Sealed
	for rows.Next() {
		var id uuid.UUID
		var stored []byte
		if err := rows.Scan(&id, &stored); err != nil {
			return nil, err
		}
		v := sealbox.Sealed{ID: id.String()}
		if key, inner, ok := Split(stored); ok {
			v.KeyID, v.Sealed = key, inner
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Replace writes next while the column still holds old after its key's two
// bytes (what NotUnder read: its nonce makes it the same value).
func (t totpColumn) Replace(ctx context.Context, next sealbox.Sealed, old []byte) (bool, error) {
	id, err := uuid.Parse(next.ID)
	if err != nil {
		return false, err
	}
	//nolint:gosec // the column is one of TOTPColumns
	q := fmt.Sprintf(`UPDATE identity.totp SET %[1]s = $1 WHERE user_id = $2 AND substring(%[1]s FROM 3) = $3`, t.column)
	tag, err := t.pool.Exec(ctx, q, Prefix(next.KeyID, next.Sealed), id, old)
	return tag.RowsAffected() == 1, err
}
