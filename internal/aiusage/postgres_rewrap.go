package aiusage

import (
	"context"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// SecretKeys is ai_settings' sealed OpenAI key for api -rewrap: one row at
// most, named "settings".
func (s *PostgresStore) SecretKeys() sealbox.Rewrapper { return secretKeys{s} }

// SecretKeyContext is what the OpenAI key is sealed under.
func SecretKeyContext(string) []byte { return keyContext }

type secretKeys struct{ s *PostgresStore }

const settingsRowID = "settings"

func (t secretKeys) NotUnder(ctx context.Context, keyID int16, after string, _ int) ([]sealbox.Sealed, error) {
	if after != "" {
		return nil, nil
	}
	rows, err := t.s.pool.Query(ctx, `SELECT key_sealed, key_id FROM ai_settings WHERE key_sealed IS NOT NULL AND key_id <> $1`, keyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sealbox.Sealed
	for rows.Next() {
		v := sealbox.Sealed{ID: settingsRowID}
		if err := rows.Scan(&v.Sealed, &v.KeyID); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (t secretKeys) Replace(ctx context.Context, next sealbox.Sealed, old []byte) (bool, error) {
	tag, err := t.s.pool.Exec(ctx, `UPDATE ai_settings SET key_sealed = $1, key_id = $2 WHERE key_sealed = $3`, next.Sealed, next.KeyID, old)
	return tag.RowsAffected() == 1, err
}
