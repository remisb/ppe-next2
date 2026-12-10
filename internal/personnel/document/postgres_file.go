package document

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// The personnel file's other writes: Show Document's reads, a document's
// changes and removal, the retention dates and Legal Hold, and shredding.

// Document reads a live document with its sealed fields, its copies' rows
// and its subject's sealed data key; ErrNotFound when there is none.
func (r *PostgresRepository) Document(ctx context.Context, id uuid.UUID) (Opened, error) {
	v, key, err := identity.ReadDocument(ctx, r.pool, id, false)
	if err != nil {
		return Opened{}, translate(err)
	}
	o := Opened{Document: fromVault(v), Sealed: v.FieldsSealed, SealedKey: key.Sealed, KeyID: key.KeyID}
	for _, c := range v.Copies {
		o.Copies = append(o.Copies, Copy{ID: c.ID, Side: Side(c.Side), ObjectKey: c.ObjectKey, SHA256: c.SHA256, Bytes: c.Bytes})
	}
	return o, nil
}

// Record inserts events in a transaction of their own.
func (r *PostgresRepository) Record(ctx context.Context, events []audit.Event) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return audit.InsertAll(ctx, tx, events)
	}))
}

// UpdateDocument locks the live document, applies mutate, and writes its
// Add to Employee Record or soft-deletes it, with the events, at the first
// event's time and by its actor; no events, no write. A removal also deletes
// the kept scan saved as the document, returning its object key.
func (r *PostgresRepository) UpdateDocument(ctx context.Context, id uuid.UUID, mutate func(cur Document) (DocumentChange, []audit.Event, error)) ([]string, error) {
	var scanKeys []string
	err := translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		scanKeys = nil
		v, _, err := identity.ReadDocument(ctx, tx, id, true)
		if err != nil {
			return err
		}
		change, events, err := mutate(fromVault(v))
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return nil
		}
		if change.Removed {
			if err := identity.Remove(ctx, tx, id, events[0].OccurredAt, actorOf(events)); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `DELETE FROM personnel.scans WHERE document_id = $1 RETURNING object_key`, id)
			if err != nil {
				return err
			}
			if scanKeys, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
				return err
			}
		} else if err := identity.SetOnEmployeeRecord(ctx, tx, id, change.OnEmployeeRecord, events[0].OccurredAt, actorOf(events)); err != nil {
			return err
		}
		return audit.InsertAll(ctx, tx, events)
	}))
	return scanKeys, err
}

// UpdateSubject locks the subject (ErrNotFound without one), applies mutate
// and writes the retention dates and hold with the events; no events, no write.
func (r *PostgresRepository) UpdateSubject(ctx context.Context, employeeID uuid.UUID, mutate func(cur Retention) (Retention, []audit.Event, error)) error {
	return translate(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		p, found, err := identity.ReadPerson(ctx, tx, employeeID, true)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		next, events, err := mutate(Retention{EmploymentEndedOn: p.EmploymentEndedOn, HoldUntil: p.HoldUntil, HoldReason: p.HoldReason})
		if err != nil || len(events) == 0 {
			return err
		}
		p.EmploymentEndedOn, p.HoldUntil, p.HoldReason = next.EmploymentEndedOn, next.HoldUntil, next.HoldReason
		p.UpdatedAt, p.UpdatedByUserID = events[0].OccurredAt, actorOf(events)
		if err := identity.SetRetention(ctx, tx, p); err != nil {
			return err
		}
		return audit.InsertAll(ctx, tx, events)
	}))
}

// Retention reads the subject's retention; false when they have no file.
func (r *PostgresRepository) Retention(ctx context.Context, employeeID uuid.UUID) (Retention, bool, error) {
	p, found, err := identity.ReadPerson(ctx, r.pool, employeeID, false)
	if err != nil || !found {
		return Retention{}, false, err
	}
	return Retention{EmploymentEndedOn: p.EmploymentEndedOn, HoldUntil: p.HoldUntil, HoldReason: p.HoldReason}, true, nil
}

// Retained lists the subjects whose period has started: their employment
// ended, or, without an end date, their employee was deleted (the UTC date
// of the deletion), so the employee service needs no call into Personnel
// files. Whether one is due is the retention rule's (ShredDue).
func (r *PostgresRepository) Retained(ctx context.Context) ([]Retained, error) {
	people, err := identity.RetainedPeople(ctx, r.pool)
	if err != nil {
		return nil, err
	}
	out := make([]Retained, len(people))
	for i, p := range people {
		out[i] = Retained{EmployeeID: p.EmployeeID, EndedOn: p.EndedOn, HoldUntil: p.HoldUntil}
	}
	return out, nil
}

// Shred deletes the person's documents (removed ones too), their copies'
// and versions' rows, the kept scans saved as them, their indexes, data key
// and row (vault.shred_person), writes events(documents) and returns the
// copies' and scans' object keys; nothing to do when they have no row, and
// errHeld while a Legal Hold keeps them on day.
func (r *PostgresRepository) Shred(ctx context.Context, employeeID uuid.UUID, day string, events func(documents int) []audit.Event) ([]string, error) {
	var keys []string
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		keys = nil
		if _, found, err := identity.ReadPerson(ctx, tx, employeeID, true); err != nil || !found {
			return err
		}
		var documents int
		var err error
		if keys, documents, err = identity.Shred(ctx, tx, employeeID, day); err != nil {
			return err
		}
		return audit.InsertAll(ctx, tx, events(documents))
	})
	if errors.Is(err, identity.ErrHeld) {
		return nil, errHeld
	}
	return keys, translate(err)
}

// actorOf is who made events, the first's actor.
func actorOf(events []audit.Event) uuid.UUID {
	if a := events[0].ActorUserID; a != nil {
		return *a
	}
	return uuid.Nil
}
