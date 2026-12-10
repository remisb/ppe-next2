package document

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// PostgresRepository keeps identity documents in the Document Vault's
// identity tables (ADR 0010, migrations 0085 and 0086: vault.people,
// person_keys, documents, identity_details, blind_indexes and the versions'
// files) through internal/vault/identity, writes the employee's row in
// employees, and links kept scans (personnel.scans) to the documents saved
// from them.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

var _ Repository = (*PostgresRepository)(nil)

// NewPostgresRepository is the identity documents' repository over pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// DocumentByNumber reads the live document with the number's index. The
// index's message holds the issuing state (keys.go), so issuingState only
// says which state that is.
func (r *PostgresRepository) DocumentByNumber(ctx context.Context, numberIndex []byte, _ string) (Ref, bool, error) {
	ref, found, err := identity.DocumentByNumber(ctx, r.pool, numberIndex)
	return Ref{EmployeeID: ref.EmployeeID, DocumentID: ref.ID}, found, err
}

// SubjectByPersonalCode reads the employee whose personal code has the index.
func (r *PostgresRepository) SubjectByPersonalCode(ctx context.Context, personalIndex []byte) (uuid.UUID, bool, error) {
	return identity.PersonByPersonalCode(ctx, r.pool, personalIndex)
}

// Subject reads the employee's subject (their person in the vault) with their sealed data key.
func (r *PostgresRepository) Subject(ctx context.Context, employeeID uuid.UUID) (Subject, bool, error) {
	key, personalIndex, found, err := identity.PersonKey(ctx, r.pool, employeeID)
	if err != nil || !found {
		return Subject{}, false, err
	}
	return Subject{EmployeeID: employeeID, PersonalIndex: personalIndex, SealedKey: key.Sealed, KeyID: key.KeyID}, true, nil
}

// PossibleDuplicates reads up to five live employees with the same first and
// last name, or the same last name and birth date, ignoring case.
func (r *PostgresRepository) PossibleDuplicates(ctx context.Context, firstName, lastName string, birthDate *string) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM employees
		WHERE deleted_at IS NULL AND (
			(lower(first_name) = lower($1) AND lower(last_name) = lower($2))
			OR ($3::text IS NOT NULL AND birth_date = $3::text::date AND lower(last_name) = lower($2)))
		ORDER BY lower(last_name), lower(first_name), id LIMIT 5`, firstName, lastName, birthDate)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

// fromVault is the vault's document as this package's (its copies' sides,
// in side order).
func fromVault(v identity.Document) Document {
	d := Document{
		ID: v.ID, EmployeeID: v.EmployeeID, Kind: Kind(v.Kind), IssuingState: v.IssuingState, IssuedOn: v.IssuedOn,
		ExpiresOn: v.ExpiresOn, OnEmployeeRecord: v.OnEmployeeRecord, Copies: make([]Side, len(v.Copies)),
		SupersededAt: v.SupersededAt, CreatedAt: v.CreatedAt, CreatedByUserID: v.CreatedByUserID,
	}
	for i, c := range v.Copies {
		d.Copies[i] = Side(c.Side)
	}
	return d
}

// Documents reads the employee's live documents, current ones first, then
// newest first, then by id (as Postgres orders uuids, byte by byte).
func (r *PostgresRepository) Documents(ctx context.Context, employeeID uuid.UUID) ([]Document, error) {
	docs, err := identity.Documents(ctx, r.pool, employeeID, "", false, false)
	if err != nil {
		return nil, err
	}
	out := make([]Document, len(docs))
	for i, d := range docs {
		out[i] = fromVault(d)
	}
	slices.SortStableFunc(out, func(a, b Document) int {
		if c := cmp.Compare(boolInt(a.SupersededAt != nil), boolInt(b.SupersededAt != nil)); c != 0 {
			return c
		}
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(a.ID[:], b.ID[:])
	})
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Save writes a document in one transaction: the employee created or locked,
// the subject created or locked, the earlier documents of the same kind
// superseded, the document and its copies' rows, the employee's changes and
// the events, Mutate deciding them under the locks.
func (r *PostgresRepository) Save(ctx context.Context, rec SaveRecord) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		doc := rec.Document
		now := doc.CreatedAt
		actor := doc.CreatedByUserID

		var cur EmployeeRecord
		if e := rec.NewEmployee; e != nil {
			if _, err := tx.Exec(ctx, `
				INSERT INTO employees (id, first_name, last_name, code, notes, created_at, updated_at, created_by_user_id, updated_by_user_id)
				VALUES ($1, $2, $3, $4, '', $5, $5, $6, $6)`, e.ID, e.FirstName, e.LastName, e.Code, now, actor); err != nil {
				return err
			}
			// Employed by the default company, from a day not recorded, as migration 0058 employed
			// everyone kept before; without a company yet the person is a candidate.
			if _, err := tx.Exec(ctx, `
				INSERT INTO employments (id, employee_id, company_id, created_at, updated_at, created_by_user_id, updated_by_user_id)
				SELECT gen_random_uuid(), $1, c.id, $2, $2, $3, $3 FROM companies c WHERE c.is_default AND c.deleted_at IS NULL`,
				e.ID, now, actor); err != nil {
				return err
			}
			cur = *e
		} else {
			cur.ID = rec.EmployeeID
			err := tx.QueryRow(ctx, `SELECT first_name, last_name, code, birth_date::text, nationality, sex
				FROM employees WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, rec.EmployeeID).
				Scan(&cur.FirstName, &cur.LastName, &cur.Code, &cur.BirthDate, &cur.Nationality, &cur.Sex)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrEmployeeNotFound
			}
			if err != nil {
				return err
			}
		}

		if s := rec.NewSubject; s != nil {
			if err := identity.InsertPerson(ctx, tx, identity.Person{EmployeeID: s.EmployeeID, CreatedAt: now, UpdatedAt: now,
				UpdatedByUserID: actor}, identity.Key{Sealed: s.SealedKey, KeyID: s.KeyID}, s.PersonalIndex); err != nil {
				return err
			}
		} else {
			if err := identity.TouchPerson(ctx, tx, rec.EmployeeID, now, actor); err != nil {
				return err
			}
			if rec.PersonalIndex != nil {
				if err := identity.AddPersonalCode(ctx, tx, rec.EmployeeID, rec.PersonalIndex, now); err != nil {
					return err
				}
			}
		}

		// The person's live documents of this kind, which this one supersedes.
		current, err := identity.Documents(ctx, tx, doc.EmployeeID, string(doc.Kind), true, true)
		if err != nil {
			return err
		}
		var superseded []Document
		for _, d := range current {
			superseded = append(superseded, fromVault(d))
		}

		next, events, err := rec.Mutate(cur, superseded)
		if err != nil {
			return err
		}
		if rec.NewEmployee == nil && employeeChanged(cur, next) {
			if _, err := tx.Exec(ctx, `UPDATE employees SET first_name = $2, last_name = $3,
				birth_date = $4::text::date, nationality = $5, sex = $6, updated_at = $7, updated_by_user_id = $8
				WHERE id = $1`, next.ID, next.FirstName, next.LastName, next.BirthDate, next.Nationality, next.Sex, now, actor); err != nil {
				return err
			}
		} else if rec.NewEmployee != nil && (next.BirthDate != nil || next.Nationality != nil || next.Sex != nil) {
			if _, err := tx.Exec(ctx, `UPDATE employees SET birth_date = $2::text::date, nationality = $3, sex = $4 WHERE id = $1`,
				next.ID, next.BirthDate, next.Nationality, next.Sex); err != nil {
				return err
			}
		}
		for _, old := range superseded {
			if err := identity.Supersede(ctx, tx, old.ID, now, actor); err != nil {
				return err
			}
		}
		v := identity.Document{
			ID: doc.ID, EmployeeID: doc.EmployeeID, Kind: string(doc.Kind), IssuingState: doc.IssuingState,
			IssuedOn: doc.IssuedOn, ExpiresOn: doc.ExpiresOn, OnEmployeeRecord: doc.OnEmployeeRecord,
			FieldsSealed: rec.Sealed, NumberIndex: rec.NumberIndex, CreatedAt: now, CreatedByUserID: actor,
		}
		for _, c := range rec.Copies {
			v.Copies = append(v.Copies, identity.Copy{ID: c.ID, Side: string(c.Side), ObjectKey: c.ObjectKey, SHA256: c.SHA256, Bytes: c.Bytes})
		}
		// The employee's link is named as the vault names one: as they are
		// called once this Save has written them.
		if err := identity.InsertDocument(ctx, tx, v, next.FirstName+" "+next.LastName); err != nil {
			return err
		}
		if rec.ScanID != uuid.Nil {
			tag, err := tx.Exec(ctx, `UPDATE personnel.scans SET state = 'saved', document_id = $2, employee_id = $3
				WHERE id = $1 AND created_by_user_id = $4 AND expires_at > $5 AND state <> 'saved'`,
				rec.ScanID, doc.ID, doc.EmployeeID, actor, now)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrScanNotFound
			}
		}
		return audit.InsertAll(ctx, tx, events)
	}))
}

// personRow is vault.people's primary key: a person's first document saved twice at once.
const personRow = "people_pkey"

// translate maps storage errors to the package's: a duplicate number or
// personal code (a save that raced another; vault/identity names them), an
// employee code in use, a missing actor, a person with no row.
func translate(err error) error {
	switch {
	case errors.Is(err, identity.ErrNumberTaken):
		return &DuplicateError{What: duplicateDocument}
	case errors.Is(err, identity.ErrPersonalCodeTaken):
		return &DuplicateError{What: duplicateOtherEmployee}
	case errors.Is(err, identity.ErrNotFound):
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505": // unique_violation
		if pgErr.ConstraintName == personRow {
			return errPersonRaced
		}
		return ErrEmployeeCodeTaken
	case "23503": // foreign_key_violation: an actor column names no user
		return ErrActorNotFound
	case "23514": // check_violation: the service validates first, so this is a bug
		return fieldErrorConstraint(pgErr.ConstraintName)
	}
	return err
}

// fieldErrorConstraint is ErrInvalid naming the constraint broken, never the value.
func fieldErrorConstraint(name string) error { return fieldError("value", "breaks "+name) }

// employeeChanged is whether a Save changes the employee's row.
func employeeChanged(cur, next EmployeeRecord) bool {
	return cur.FirstName != next.FirstName || cur.LastName != next.LastName ||
		!eq(cur.BirthDate, next.BirthDate) || !eq(cur.Nationality, next.Nationality) || !eq(cur.Sex, next.Sex)
}
