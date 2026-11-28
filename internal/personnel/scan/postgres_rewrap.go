package scan

import (
	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/platform/sealedtable"
)

// ScanKeys is personnel.scans' data keys for api -rewrap, rewritten by the
// owner's personnel.rewrap_scan_key (migration 0069).
func (r *PostgresRepository) ScanKeys() sealedtable.Table {
	return sealedtable.Table{
		Pool: r.pool,
		SelectSQL: `SELECT id, sealed_key, key_id FROM personnel.scans
			WHERE key_id <> $1 AND id > $2 ORDER BY id LIMIT $3`,
		ReplaceSQL: `SELECT personnel.rewrap_scan_key($1, $2, $3, $4)`,
	}
}

// KeyContext is what a kept scan's data key is sealed under, by id.
func KeyContext(id string) []byte {
	scan, _ := uuid.Parse(id)
	return keyContext(scan)
}
