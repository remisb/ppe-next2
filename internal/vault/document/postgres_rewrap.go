package document

import (
	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/platform/sealedtable"
)

// DocumentKeys is vault.document_keys for api -rewrap: each sealed
// document's data key, rewritten by the owner's vault.rewrap_document_key
// (migration 0069). Renders' keys are not rewrapped: the upkeep removes
// renders within the hour.
func (r *PostgresRepository) DocumentKeys() sealedtable.Table {
	return sealedtable.Table{
		Pool: r.pool,
		SelectSQL: `SELECT document_id, sealed_key, key_id FROM vault.document_keys
			WHERE key_id <> $1 AND document_id > $2 ORDER BY document_id LIMIT $3`,
		ReplaceSQL: `SELECT vault.rewrap_document_key($1, $2, $3, $4)`,
	}
}

// DocumentKeyContext is what a sealed document's data key is sealed under, by id.
func DocumentKeyContext(id string) []byte {
	doc, _ := uuid.Parse(id)
	return keyContext(doc)
}
