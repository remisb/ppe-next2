package document

import (
	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/platform/sealedtable"
)

// SubjectKeys is personnel.subject_keys for api -rewrap: each person's data
// key, rewritten by the owner's personnel.rewrap_subject_key (migration 0069).
func (r *PostgresRepository) SubjectKeys() sealedtable.Table {
	return sealedtable.Table{
		Pool: r.pool,
		SelectSQL: `SELECT employee_id, sealed_key, key_id FROM personnel.subject_keys
			WHERE key_id <> $1 AND employee_id > $2 ORDER BY employee_id LIMIT $3`,
		ReplaceSQL: `SELECT personnel.rewrap_subject_key($1, $2, $3, $4)`,
	}
}

// SubjectKeyContext is what a person's data key is sealed under, by id.
func SubjectKeyContext(id string) []byte {
	employee, _ := uuid.Parse(id)
	return subjectKeyContext(employee)
}
