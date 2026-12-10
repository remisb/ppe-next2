package identity

import (
	"crypto/hmac"
	"crypto/sha256"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/sealbox"
)

// The person key scope's sealing (ADR 0010, A16-5): a person's data key is
// sealed by the master (API_PERSONNEL_KEY) and seals every field and copy of
// their identity documents; the blind indexes are HMAC-SHA256 under the index
// key (API_PERSONNEL_INDEX_KEY). The contexts keep Personnel files' names
// (ppe.personnel.*): the rows moved with their ciphertexts, so they stay
// bound to them. Personnel files calls these through its Keys.

// PersonKeyContext binds a person's sealed data key to them.
func PersonKeyContext(employee uuid.UUID) []byte {
	return []byte("ppe.personnel.subject_key.v1|" + employee.String())
}

// DocumentContext binds a document's sealed fields to it.
func DocumentContext(document uuid.UUID) []byte {
	return []byte("ppe.personnel.document.v1|" + document.String())
}

// CopyContext binds a copy's sealed JPEG to it.
func CopyContext(copyID uuid.UUID) []byte {
	return []byte("ppe.personnel.copy.v1|" + copyID.String())
}

// NumberIndex is the blind index of a document number under indexKey: its
// purpose and issuing state in the message, so an index never matches across
// them (one live document per number and state, NumberPurpose).
func NumberIndex(indexKey []byte, issuingState, number string) []byte {
	return mac(indexKey, "number|"+issuingState+"|"+number)
}

// PersonalCodeIndex is the blind index of a personal code under indexKey
// (PersonalCodePurpose).
func PersonalCodeIndex(indexKey []byte, code string) []byte {
	return mac(indexKey, "personal_code|"+code)
}

// mac is HMAC-SHA256 of msg under key.
func mac(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// NewPersonKey is a fresh data key for employee, and it sealed by master.
func NewPersonKey(master sealbox.Sealer, employee uuid.UUID) (*sealbox.Box, []byte, int16, error) {
	return sealbox.NewDataKey(master, PersonKeyContext(employee))
}

// OpenPersonKey opens employee's sealed data key; sealbox.ErrOpen when it does
// not open (another person's, another master, a changed byte).
func OpenPersonKey(master sealbox.Sealer, employee uuid.UUID, sealed []byte, keyID int16) (*sealbox.Box, error) {
	return sealbox.OpenDataKey(master, sealed, keyID, PersonKeyContext(employee))
}
