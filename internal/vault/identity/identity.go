// Package identity is the Document Vault's storage of identity documents
// (ADR 0010): Personnel files' passports, ID cards and residence permits,
// sealed with their person's key (vault.person_keys) and found by blind
// indexes (vault.blind_indexes), in the vault's own tables (migration 0085).
//
// It holds rows, never plaintext, and the person scope's sealing (keys.go,
// A16-5): the contexts (ppe.personnel.*), the blind indexes' HMACs and a
// person's data key. Personnel files seals and opens with them and calls the
// storage functions inside its own transactions (since A16-3); the vault lists
// these documents to Personnel files' readers (A16-4), opens none, and
// shreds a person when due (internal/vault/document, A16-5).
package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/remisb/ppe-next2/internal/vault"
)

// The blind indexes' purposes.
const (
	// NumberPurpose is a document's number, its issuing state in the HMAC's
	// message: taken while the document is not removed.
	NumberPurpose = "identity.number"
	// PersonalCodePurpose is a person's personal code: taken while they exist.
	PersonalCodePurpose = "person.personal_code"
)

// TypePrefix starts every identity type's key; the rest is Personnel files' kind.
const TypePrefix = "identity."

// Label is every identity document's one label.
const Label = vault.LabelPersonnel

// Sides are the roles a copy may have, a version's files.
var Sides = []string{"page", "front", "back", "portrait"}

// Errors.
var (
	ErrNotFound = errors.New("identity: not found")
	// ErrNumberTaken: a live document has the number (the same HMAC).
	ErrNumberTaken = errors.New("identity: the number is another document's")
	// ErrPersonalCodeTaken: another person has the personal code.
	ErrPersonalCodeTaken = errors.New("identity: the personal code is another person's")
	// ErrHeld: the person is under a Legal Hold on the day.
	ErrHeld = errors.New("identity: the person is held")
)

// The shredding's event (ADR 0003, ADR 0010: its name, entity and payload
// unchanged from Personnel files'): a person's identity documents shredded
// by the retention rule, by no one, {"documents", "retention_months"}.
const (
	EventFileShredded = "personnel.file_shredded"
	EventEntity       = "employee"
)

// Person is someone with identity documents (vault.people): Personnel files'
// end of their employment and the Legal Hold on all their documents.
type Person struct {
	EmployeeID        uuid.UUID
	EmploymentEndedOn *string
	HoldUntil         *string
	HoldReason        *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	UpdatedByUserID   uuid.UUID
}

// Key is a person's data key, sealed under API_PERSONNEL_KEY.
type Key struct {
	Sealed []byte
	KeyID  int16
}

// Copy is a document's copy: a version's file in the role of its side, its
// bytes sealed under the person's key in the files store.
type Copy struct {
	ID        uuid.UUID
	Side      string
	ObjectKey string
	SHA256    []byte
	Bytes     int
}

// Document is an identity document's row: the vault's columns it uses, its
// details and its number's blind index.
type Document struct {
	ID               uuid.UUID
	EmployeeID       uuid.UUID
	Kind             string
	IssuingState     string
	IssuedOn         *string
	ExpiresOn        string
	OnEmployeeRecord bool
	// FieldsSealed are its fields (number, names, dates) sealed under the person's key.
	FieldsSealed []byte
	// NumberIndex is its number's HMAC; read back only by DocumentByNumber.
	NumberIndex     []byte
	Copies          []Copy
	SupersededAt    *time.Time
	CreatedAt       time.Time
	CreatedByUserID uuid.UUID
}

// Ref is a document and whose it is.
type Ref struct {
	ID         uuid.UUID
	EmployeeID uuid.UUID
}

// Retained is a person whose retention has started: their end day (their
// employment's end, or else their employee's deletion day in UTC) and hold.
type Retained struct {
	EmployeeID uuid.UUID
	EndedOn    string
	HoldUntil  *string
}

// Type is the vault type of kind.
func Type(kind string) string { return TypePrefix + kind }

// Kind is the kind of an identity type; false for another type.
func Kind(typ string) (string, bool) {
	return strings.CutPrefix(typ, TypePrefix)
}

// FileName is a copy's file name in the vault (vault.files needs one): its side.
func FileName(side string) string { return side + ".jpg" }

// Hash is an identity version's document_hash: the hex SHA-256 of the lines
// "side:sha256-in-hex", in side order, joined by "\n" (the empty string for
// none). HashSQL computes the same in Postgres, as migration 0086 does.
func Hash(copies []Copy) string {
	lines := make([]string, len(copies))
	for i, c := range copies {
		lines[i] = c.Side + ":" + hex.EncodeToString(c.SHA256)
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// HashSQL is Hash over rows of side and sha256 (bytea), an aggregate:
// SELECT <HashSQL> FROM (...) c(side, sha256).
const HashSQL = `encode(sha256(convert_to(coalesce(string_agg(side || ':' || encode(sha256, 'hex'), E'\n' ORDER BY side COLLATE "C"), ''), 'UTF8')), 'hex')`

// The unique indexes whose violations are the package's errors (0085).
const (
	numberIndex       = "vault_blind_indexes_number_idx"
	personalCodeIndex = "vault_blind_indexes_personal_code_idx"
)

// Translate maps a violation of a blind index's uniqueness to ErrNumberTaken
// or ErrPersonalCodeTaken; anything else is returned as it is.
func Translate(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return err
	}
	switch pgErr.ConstraintName {
	case numberIndex:
		return ErrNumberTaken
	case personalCodeIndex:
		return ErrPersonalCodeTaken
	}
	return err
}
