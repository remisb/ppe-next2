package document

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/remisb/foundation/retention"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/vault/identity"
)

// Identity documents' retention (ADR 0010 decision 4, A16-5): kept per
// person, not per document. A person is due the given months after the exact
// day their employment ended (Personnel files' Mark Employment Ended, else the
// UTC day their employee was deleted), unless a Legal Hold on them runs
// through today; then every document of theirs, removed ones and the kept
// scans saved as them included, goes with their data key in one hard delete
// (vault.shred_person). The documents' own loop (ShredDue) never sees them.

// Persons is the person scope's storage the shredding needs:
// PostgresRepository's (internal/vault/identity).
type Persons interface {
	// RetainedPeople are the people whose period has started.
	RetainedPeople(ctx context.Context) ([]identity.Retained, error)
	// ShredPerson shreds employee on day and writes events(documents) in one
	// transaction, returning the objects' keys and whether there was anyone
	// to shred; identity.ErrHeld while a Legal Hold keeps them. An error from
	// events rolls the shredding back: none without its record.
	ShredPerson(ctx context.Context, employee uuid.UUID, day string, events func(documents int) ([]audit.Event, error)) ([]string, bool, error)
}

// EmployeeForgetter clears a shredded person from what else names them: the
// AI usage ledger's link to the employee (its calls and cost stay).
type EmployeeForgetter interface {
	ClearEmployee(ctx context.Context, employeeID uuid.UUID) error
}

// WithPersonRetention lets ShredPeopleDue shred people (persons) and clear
// them from the AI usage ledger (forget; nil for none).
func WithPersonRetention(persons Persons, forget EmployeeForgetter) Option {
	return func(s *Service) { s.persons, s.forget = persons, forget }
}

// ShreddedPeople is what ShredPeopleDue did.
type ShreddedPeople struct {
	People int
	// Failed are the people whose due day or shredding failed; the log names them.
	Failed int
}

// ShredPeopleDue shreds every person due under months (the retention period,
// API_PERSONNEL_RETENTION_MONTHS), recording personnel.file_shredded on the
// employee by no one, then clears them from AI usage and deletes their
// objects. A rule, not an action: run again, or after a restore, it shreds
// again what the rule says is gone. A Legal Hold set since the listing keeps
// the person (skipped, not failed).
func (s *Service) ShredPeopleDue(ctx context.Context, months int, logger *slog.Logger) (ShreddedPeople, error) {
	var out ShreddedPeople
	if months < 1 {
		return out, errors.New("vault: the identity documents' retention period must be at least a month")
	}
	if s.persons == nil {
		// Never nothing to do: the upkeep would report success while no one
		// due is shredded.
		return out, errors.New("vault: the identity documents' shredding has no person storage (WithPersonRetention)")
	}
	retained, err := s.persons.RetainedPeople(ctx)
	if err != nil {
		return out, err
	}
	today, class := s.today(), retention.Class{Months: months, Count: retention.ExactDay}
	for _, r := range retained {
		employee := r.EmployeeID
		due, err := class.DueDay(r.EndedOn)
		if err != nil {
			out.Failed++
			logger.Error("personnel file retention failed", slog.String("employee", employee.String()), slog.Any("error", err))
			continue
		}
		if !retention.IsDue(&due, today) || retention.Held(r.HoldUntil, today) {
			continue
		}
		keys, shredded, err := s.persons.ShredPerson(ctx, employee, today, func(documents int) ([]audit.Event, error) {
			ev, err := audit.New(s.newID(), nil, identity.EventFileShredded, identity.EventEntity, employee, s.now(), nil,
				map[string]any{"documents": documents, "retention_months": months})
			return []audit.Event{ev}, err
		})
		if errors.Is(err, identity.ErrHeld) {
			continue // held since it was listed
		}
		if err != nil {
			out.Failed++
			logger.Error("personnel file shredding failed", slog.String("employee", employee.String()), slog.Any("error", err))
			continue
		}
		if !shredded {
			continue // gone since it was listed
		}
		out.People++
		if s.forget != nil {
			if err := s.forget.ClearEmployee(context.WithoutCancel(ctx), employee); err != nil {
				logger.Error("clearing a shredded person from AI usage failed", slog.String("employee", employee.String()), slog.Any("error", err))
			}
		}
		if s.store != nil {
			for _, k := range keys {
				if err := s.store.Delete(context.WithoutCancel(ctx), k); err != nil {
					// Unreadable without the key already; logged for the bucket's sake.
					logger.Warn("a shredded copy's object was not deleted", slog.String("object", k), slog.Any("error", err))
				}
			}
		}
	}
	return out, nil
}

// RetainedPeople lists the people whose period has started
// (identity.RetainedPeople).
func (r *PostgresRepository) RetainedPeople(ctx context.Context) ([]identity.Retained, error) {
	return identity.RetainedPeople(ctx, r.pool)
}

// ShredPerson shreds employee on day (identity.Shred, vault.shred_person) and
// writes events(documents) in one transaction, rolled back when events fails;
// nothing to do when they have no row.
func (r *PostgresRepository) ShredPerson(ctx context.Context, employee uuid.UUID, day string, events func(documents int) ([]audit.Event, error)) ([]string, bool, error) {
	var keys []string
	var found bool
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		keys, found = nil, false
		var err error
		if _, found, err = identity.ReadPerson(ctx, tx, employee, true); err != nil || !found {
			return err
		}
		var documents int
		if keys, documents, err = identity.Shred(ctx, tx, employee, day); err != nil {
			return err
		}
		evs, err := events(documents)
		if err != nil {
			return err
		}
		return audit.InsertAll(ctx, tx, evs)
	})
	if err != nil {
		return nil, false, err
	}
	return keys, found, nil
}

var _ Persons = (*PostgresRepository)(nil)
