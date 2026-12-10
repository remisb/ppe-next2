package document

import (
	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/platform/sealedtable"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// SubjectKeys is vault.person_keys for api -rewrap: each person's data key,
// rewritten by the owner's vault.rewrap_person_key (migration 0085), still
// sealed under SubjectKeyContext.
func (r *PostgresRepository) SubjectKeys() sealedtable.Table {
	return identity.PersonKeys(r.pool)
}

// SubjectKeyContext is what a person's data key is sealed under, by id.
func SubjectKeyContext(id string) []byte {
	employee, _ := uuid.Parse(id)
	return subjectKeyContext(employee)
}
