package identity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/ppe-next2/internal/platform/sealedtable"
	"github.com/remisb/ppe-next2/internal/vault"
)

// DB is a transaction or a pool: the reads take either, the writes are
// meant for the caller's transaction, with its audit events.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var (
	_ DB = pgx.Tx(nil)
	_ DB = (*pgxpool.Pool)(nil)
)

// InsertPerson adds a person with their data key and, when known, their
// personal code's index (ErrPersonalCodeTaken when another person has it).
func InsertPerson(ctx context.Context, db DB, p Person, key Key, personalIndex []byte) error {
	if _, err := db.Exec(ctx, `INSERT INTO vault.people (employee_id, employment_ended_on, hold_until, hold_reason,
		created_at, updated_at, updated_by_user_id) VALUES ($1, $2::text::date, $3::text::date, $4, $5, $6, $7)`,
		p.EmployeeID, p.EmploymentEndedOn, p.HoldUntil, p.HoldReason, p.CreatedAt, p.UpdatedAt, p.UpdatedByUserID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.person_keys (employee_id, sealed_key, key_id, created_at) VALUES ($1, $2, $3, $4)`,
		p.EmployeeID, key.Sealed, key.KeyID, p.CreatedAt); err != nil {
		return err
	}
	if personalIndex == nil {
		return nil
	}
	return AddPersonalCode(ctx, db, p.EmployeeID, personalIndex, p.CreatedAt)
}

// AddPersonalCode records the person's personal code's index unless they
// have one (a person's code never changes); ErrPersonalCodeTaken when another
// person has it.
func AddPersonalCode(ctx context.Context, db DB, employee uuid.UUID, index []byte, at time.Time) error {
	_, err := db.Exec(ctx, `INSERT INTO vault.blind_indexes (purpose, digest, employee_id, created_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (employee_id) WHERE purpose = 'person.personal_code' DO NOTHING`, PersonalCodePurpose, index, employee, at)
	return Translate(err)
}

// ReadPerson reads a person, locking their row when lock; false when they have none.
func ReadPerson(ctx context.Context, db DB, employee uuid.UUID, lock bool) (Person, bool, error) {
	sql := `SELECT employee_id, employment_ended_on::text, hold_until::text, hold_reason, created_at, updated_at, updated_by_user_id
		FROM vault.people WHERE employee_id = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	var p Person
	err := db.QueryRow(ctx, sql, employee).Scan(&p.EmployeeID, &p.EmploymentEndedOn, &p.HoldUntil, &p.HoldReason,
		&p.CreatedAt, &p.UpdatedAt, &p.UpdatedByUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Person{}, false, nil
	}
	return p, err == nil, err
}

// PersonKey reads a person's data key and their personal code's index (nil
// when none is on file); false when they have no row.
func PersonKey(ctx context.Context, db DB, employee uuid.UUID) (Key, []byte, bool, error) {
	var key Key
	var personalIndex []byte
	err := db.QueryRow(ctx, `SELECT k.sealed_key, k.key_id,
			(SELECT b.digest FROM vault.blind_indexes b WHERE b.purpose = $2 AND b.employee_id = k.employee_id)
		FROM vault.person_keys k WHERE k.employee_id = $1`, employee, PersonalCodePurpose).
		Scan(&key.Sealed, &key.KeyID, &personalIndex)
	if errors.Is(err, pgx.ErrNoRows) {
		return Key{}, nil, false, nil
	}
	if err != nil {
		return Key{}, nil, false, err
	}
	return key, personalIndex, true, nil
}

// TouchPerson records a change to a person's documents at at by actor
// (Personnel files writes it with every Save); ErrNotFound when they have no row.
func TouchPerson(ctx context.Context, db DB, employee uuid.UUID, at time.Time, actor uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE vault.people SET updated_at = $2, updated_by_user_id = $3 WHERE employee_id = $1`,
		employee, at, actor)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetRetention writes a person's end day and hold.
func SetRetention(ctx context.Context, db DB, p Person) error {
	tag, err := db.Exec(ctx, `UPDATE vault.people SET employment_ended_on = $2::text::date, hold_until = $3::text::date,
		hold_reason = $4, updated_at = $5, updated_by_user_id = $6 WHERE employee_id = $1`,
		p.EmployeeID, p.EmploymentEndedOn, p.HoldUntil, p.HoldReason, p.UpdatedAt, p.UpdatedByUserID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// PersonByPersonalCode is whose personal code has index.
func PersonByPersonalCode(ctx context.Context, db DB, index []byte) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT employee_id FROM vault.blind_indexes WHERE purpose = $1 AND digest = $2`,
		PersonalCodePurpose, index).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// DocumentByNumber is the live (not removed) document whose number has index.
func DocumentByNumber(ctx context.Context, db DB, index []byte) (Ref, bool, error) {
	var r Ref
	err := db.QueryRow(ctx, `SELECT document_id, employee_id FROM vault.blind_indexes
		WHERE purpose = $1 AND digest = $2 AND live`, NumberPurpose, index).Scan(&r.ID, &r.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ref{}, false, nil
	}
	return r, err == nil, err
}

// InsertDocument adds a live document of its person's (who must exist): the
// vault's row (type identity.<kind>, sealed, no title or number, valid from
// its issue to its expiry, label personnel), its details, its one version
// (whose id is the document's), a file per copy, its text skipped, its
// locked link to the employee under holder (their name, as the vault labels
// an employee's link), its number's index (ErrNumberTaken when a live
// document has it) and its search words.
func InsertDocument(ctx context.Context, db DB, d Document, holder string) error {
	typ := Type(d.Kind)
	t, ok := vault.TypeOf(typ)
	if !ok {
		return errors.New("identity: " + typ + " is no type")
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.documents (id, type, type_words, title, valid_from, valid_until, origin,
		sealed, labels, person_id, created_at, created_by_user_id, updated_at, updated_by_user_id)
		VALUES ($1, $2, $3, '', $4::text::date, $5::text::date, $6, true, $7, $8, $9, $10, $9, $10)`,
		d.ID, typ, t.Words, d.IssuedOn, d.ExpiresOn, vault.Uploaded, []string{Label}, d.EmployeeID, d.CreatedAt, d.CreatedByUserID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.identity_details (document_id, issuing_state, on_employee_record, fields_sealed)
		VALUES ($1, $2, $3, $4)`, d.ID, d.IssuingState, d.OnEmployeeRecord, d.FieldsSealed); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.versions (id, document_id, number, origin, document_hash, created_at, created_by_user_id)
		VALUES ($1, $1, 1, 'original', $2, $3, $4)`, d.ID, Hash(d.Copies), d.CreatedAt, d.CreatedByUserID); err != nil {
		return err
	}
	for _, c := range d.Copies {
		if _, err := db.Exec(ctx, `INSERT INTO vault.files (id, version_id, role, object_key, file_name, content_type,
			size_bytes, sha256, sealed, created_at, created_by_user_id) VALUES ($1, $2, $3, $4, $5, 'image/jpeg', $6, encode($7::bytea, 'hex'), true, $8, $9)`,
			c.ID, d.ID, c.Side, c.ObjectKey, FileName(c.Side), c.Bytes, c.SHA256, d.CreatedAt, d.CreatedByUserID); err != nil {
			return err
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.version_text (version_id, state) VALUES ($1, 'skipped')`, d.ID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.links (document_id, subject_kind, subject_id, employee_id, label, locked,
		created_at, created_by_user_id) VALUES ($1, 'employee', $2, $2, $3, true, $4, $5)`,
		d.ID, d.EmployeeID, holder, d.CreatedAt, d.CreatedByUserID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO vault.blind_indexes (purpose, digest, employee_id, document_id, created_at)
		VALUES ($1, $2, $3, $4, $5)`, NumberPurpose, d.NumberIndex, d.EmployeeID, d.ID, d.CreatedAt); err != nil {
		return Translate(err)
	}
	_, err := db.Exec(ctx, `SELECT vault.refresh_search($1)`, d.ID)
	return err
}

// documentColumns read a Document (without its fields, copies and index);
// d is vault.documents, i vault.identity_details.
const documentColumns = `d.id, d.person_id, substr(d.type, length('` + TypePrefix + `') + 1), i.issuing_state,
	d.valid_from::text, d.valid_until::text, i.on_employee_record, i.superseded_at, d.created_at, d.created_by_user_id`

func scanDocument(row pgx.Row, extra ...any) (Document, error) {
	var d Document
	err := row.Scan(append([]any{&d.ID, &d.EmployeeID, &d.Kind, &d.IssuingState, &d.IssuedOn, &d.ExpiresOn,
		&d.OnEmployeeRecord, &d.SupersededAt, &d.CreatedAt, &d.CreatedByUserID}, extra...)...)
	d.CreatedAt = d.CreatedAt.UTC()
	if d.SupersededAt != nil {
		at := d.SupersededAt.UTC()
		d.SupersededAt = &at
	}
	return d, err
}

// Documents are the person's live documents, oldest first, with their
// copies; current only those not superseded, of kind when it is not empty;
// lock locks their rows.
func Documents(ctx context.Context, db DB, employee uuid.UUID, kind string, current, lock bool) ([]Document, error) {
	sql := `SELECT ` + documentColumns + ` FROM vault.documents d JOIN vault.identity_details i ON i.document_id = d.id
		WHERE d.person_id = $1 AND d.deleted_at IS NULL AND ($2 = '' OR d.type = '` + TypePrefix + `' || $2)
		AND (NOT $3 OR i.superseded_at IS NULL) ORDER BY d.created_at, d.id`
	if lock {
		sql += ` FOR UPDATE OF d, i`
	}
	rows, err := db.Query(ctx, sql, employee, kind, current)
	if err != nil {
		return nil, err
	}
	out := make([]Document, 0)
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Copies, err = copies(ctx, db, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ReadDocument is a live document with its sealed fields and copies, and its
// person's key; lock locks its rows. ErrNotFound for none or a removed one.
func ReadDocument(ctx context.Context, db DB, id uuid.UUID, lock bool) (Document, Key, error) {
	sql := `SELECT ` + documentColumns + `, i.fields_sealed, k.sealed_key, k.key_id
		FROM vault.documents d JOIN vault.identity_details i ON i.document_id = d.id
		JOIN vault.person_keys k ON k.employee_id = d.person_id
		WHERE d.id = $1 AND d.deleted_at IS NULL`
	if lock {
		sql += ` FOR UPDATE OF d, i`
	}
	var key Key
	var fields []byte
	d, err := scanDocument(db.QueryRow(ctx, sql, id), &fields, &key.Sealed, &key.KeyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, Key{}, ErrNotFound
	}
	if err != nil {
		return Document{}, Key{}, err
	}
	d.FieldsSealed = fields
	if d.Copies, err = copies(ctx, db, id); err != nil {
		return Document{}, Key{}, err
	}
	return d, key, nil
}

// copies are a document's copies in side order.
func copies(ctx context.Context, db DB, id uuid.UUID) ([]Copy, error) {
	rows, err := db.Query(ctx, `SELECT id, role, object_key, decode(sha256, 'hex'), size_bytes FROM vault.files
		WHERE version_id = $1 AND role = ANY ($2) ORDER BY role COLLATE "C"`, id, Sides)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Copy, error) {
		var c Copy
		err := row.Scan(&c.ID, &c.Side, &c.ObjectKey, &c.SHA256, &c.Bytes)
		return c, err
	})
}

// Supersede marks a live document superseded at at by actor.
func Supersede(ctx context.Context, db DB, id uuid.UUID, at time.Time, actor uuid.UUID) error {
	if _, err := db.Exec(ctx, `UPDATE vault.identity_details SET superseded_at = $2 WHERE document_id = $1`, id, at); err != nil {
		return err
	}
	return touch(ctx, db, id, at, actor)
}

// SetOnEmployeeRecord writes a live document's Add to Employee Record.
func SetOnEmployeeRecord(ctx context.Context, db DB, id uuid.UUID, on bool, at time.Time, actor uuid.UUID) error {
	if _, err := db.Exec(ctx, `UPDATE vault.identity_details SET on_employee_record = $2 WHERE document_id = $1`, id, on); err != nil {
		return err
	}
	return touch(ctx, db, id, at, actor)
}

// Remove soft-deletes a live document and frees its number; its copies stay
// until its person is shredded (Personnel files' rule, ADR 0010 decision 3).
func Remove(ctx context.Context, db DB, id uuid.UUID, at time.Time, actor uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE vault.documents SET deleted_at = $2, deleted_by_user_id = $3, updated_at = $2,
		updated_by_user_id = $3 WHERE id = $1 AND person_id IS NOT NULL AND deleted_at IS NULL`, id, at, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = db.Exec(ctx, `UPDATE vault.blind_indexes SET live = false WHERE document_id = $1`, id)
	return err
}

// touch records a change to a live document.
func touch(ctx context.Context, db DB, id uuid.UUID, at time.Time, actor uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE vault.documents SET updated_at = $2, updated_by_user_id = $3
		WHERE id = $1 AND person_id IS NOT NULL AND deleted_at IS NULL`, id, at, actor)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// RetainedPeople are the people whose period has started: their employment
// ended, or, without an end date, their employee was deleted (that day in
// UTC). Whether one is due is the retention rule's.
func RetainedPeople(ctx context.Context, db DB) ([]Retained, error) {
	rows, err := db.Query(ctx, `SELECT p.employee_id,
			coalesce(p.employment_ended_on, (e.deleted_at AT TIME ZONE 'UTC')::date)::text, p.hold_until::text
		FROM vault.people p JOIN employees e ON e.id = p.employee_id
		WHERE coalesce(p.employment_ended_on, (e.deleted_at AT TIME ZONE 'UTC')::date) IS NOT NULL
		ORDER BY p.employee_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Retained, error) {
		var r Retained
		err := row.Scan(&r.EmployeeID, &r.EndedOn, &r.HoldUntil)
		return r, err
	})
}

// Shred deletes the person and everything of theirs (vault.shred_person) and
// answers the object keys to delete from the store (their copies and kept
// scans) and how many documents went, removed ones included. Nothing for
// someone with no row; ErrHeld while they are held on day (YYYY-MM-DD).
func Shred(ctx context.Context, db DB, employee uuid.UUID, day string) (keys []string, documents int, err error) {
	p, ok, err := ReadPerson(ctx, db, employee, true)
	if err != nil || !ok {
		return nil, 0, err
	}
	if p.HoldUntil != nil && *p.HoldUntil >= day {
		return nil, 0, ErrHeld
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM vault.documents WHERE person_id = $1`, employee).Scan(&documents); err != nil {
		return nil, 0, err
	}
	rows, err := db.Query(ctx, `SELECT vault.shred_person($1, $2::text::date)`, employee, day)
	if err != nil {
		return nil, 0, err
	}
	keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, 0, err
	}
	return keys, documents, nil
}

// PersonKeys is vault.person_keys for api -rewrap: each person's data key,
// rewritten by the owner's vault.rewrap_person_key.
func PersonKeys(pool *pgxpool.Pool) sealedtable.Table {
	return sealedtable.Table{
		Pool: pool,
		SelectSQL: `SELECT employee_id, sealed_key, key_id FROM vault.person_keys
			WHERE key_id <> $1 AND employee_id > $2 ORDER BY employee_id LIMIT $3`,
		ReplaceSQL: `SELECT vault.rewrap_person_key($1, $2, $3, $4)`,
	}
}
