package employee

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Migris is a person's application to Migris, Lithuania's migration
// information system, as the staff record it (WARE-70, migration 0089; the
// rules are docs/specs/employee-service.md, "Migris"). It is part of the
// profile (FieldProfile). Dates are ISO (YYYY-MM-DD). Anyone may be
// submitted, a candidate, an employee (again, for an extension) or a former
// employee (WARE-72, which undid WARE-71's candidates only).
type Migris struct {
	// SubmittedOn is the day the documents were submitted.
	SubmittedOn string `json:"submitted_on"`
	// Status is Migris's answer: waiting until one is recorded.
	Status MigrisStatus `json:"status"`
	// RespondedOn is the day Migris answered, if recorded.
	RespondedOn *string `json:"responded_on"`
	Notes       string  `json:"notes"`
	// ValidUntil is the last day of the permit Migris granted (WARE-73), typed
	// with an Approved answer. It belongs to the permit: a new submission keeps
	// it, and only a new Approved answer replaces it (migration 0090).
	ValidUntil *string `json:"valid_until"`
}

// MigrisStatus is where a submission stands.
type MigrisStatus string

const (
	MigrisWaiting  MigrisStatus = "waiting"
	MigrisApproved MigrisStatus = "approved"
	MigrisRejected MigrisStatus = "rejected"
)

// Valid reports whether s is one of the three statuses.
func (s MigrisStatus) Valid() bool {
	return s == MigrisWaiting || s == MigrisApproved || s == MigrisRejected
}

// The Migris events, on the employee. Notes may hold personal details, so
// their text is never recorded: a change is notes_changed.
const (
	// EventMigrisSubmitted: Submit for Migris; after is the submission day,
	// before the submission it replaced, if any.
	EventMigrisSubmitted = "employee.migris_submitted"
	// EventMigrisUpdated: Update Migris; before and after are what changed.
	EventMigrisUpdated = "employee.migris_updated"
)

// MigrisParams are Update Migris's: the status, the day Migris answered
// (optional), notes and, with Approved only, the permit's valid until day
// (optional; with Approved, none clears it).
type MigrisParams struct {
	Status      MigrisStatus
	RespondedOn *string
	Notes       string
	ValidUntil  *string
}

// Validate trims the notes and makes a blank day nil, then checks the status,
// the day's shape and the notes' length.
func (p *MigrisParams) Validate() error {
	p.RespondedOn = blankToNil(p.RespondedOn)
	p.ValidUntil = blankToNil(p.ValidUntil)
	p.Notes = strings.TrimSpace(p.Notes)
	switch {
	case !p.Status.Valid():
		return fieldError("status", "must be waiting, approved or rejected")
	case p.ValidUntil != nil && p.Status != MigrisApproved:
		return fieldError("valid_until", "is given only with an approved answer")
	case p.ValidUntil != nil && p.RespondedOn != nil && *p.ValidUntil < *p.RespondedOn:
		return fieldError("valid_until", "must not be before responded_on")
	// Characters, as the form's maxLength and the CHECK count them: a Russian note is two bytes a letter.
	case utf8.RuneCountInString(p.Notes) > maxNotesLen:
		return fieldError("notes", "is too long")
	}
	if err := checkDate("valid_until", p.ValidUntil); err != nil {
		return err
	}
	return checkDate("responded_on", p.RespondedOn)
}

// migrisJSON is a submission as the events record it: never the notes.
type migrisJSON struct {
	SubmittedOn string       `json:"submitted_on"`
	Status      MigrisStatus `json:"status"`
	RespondedOn *string      `json:"responded_on"`
	ValidUntil  *string      `json:"valid_until,omitempty"`
}

func migrisOf(m *Migris) *migrisJSON {
	if m == nil {
		return nil
	}
	return &migrisJSON{SubmittedOn: m.SubmittedOn, Status: m.Status, RespondedOn: m.RespondedOn, ValidUntil: m.ValidUntil}
}

// SubmitMigris records that the person's documents were submitted to Migris
// on submittedOn: the status becomes waiting, and an earlier answer, its day
// and notes are cleared (a new submission, after a rejection or for an
// extension, say); the permit's valid until day stays (WARE-73). It records
// employee.migris_submitted and needs may.Profile.
func (s *Service) SubmitMigris(ctx context.Context, id uuid.UUID, submittedOn string, who kit.Principal, actor uuid.UUID) (Employee, error) {
	if err := guard(s.rightsOf(ctx, who), actor); err != nil {
		return Employee{}, err
	}
	day := blankToNil(&submittedOn)
	if day == nil {
		return Employee{}, fieldError("submitted_on", "is required")
	}
	if err := checkDate("submitted_on", day); err != nil {
		return Employee{}, err
	}
	return s.repo.Update(ctx, id, func(cur Employee) (Employee, []audit.Event, error) {
		now := s.now()
		next := cur
		next.Migris = &Migris{SubmittedOn: *day, Status: MigrisWaiting}
		if cur.Migris != nil {
			next.Migris.ValidUntil = cur.Migris.ValidUntil
		}
		next.UpdatedAt, next.UpdatedByUserID = now, actor
		var before any
		if cur.Migris != nil {
			before = migrisOf(cur.Migris)
		}
		ev, err := s.event(actor, EventMigrisSubmitted, cur.ID, now, before, migrisOf(next.Migris))
		if err != nil {
			return cur, nil, err
		}
		return next, []audit.Event{*ev}, nil
	})
}

// UpdateMigris records Migris's answer to the submission: its status, the day
// it came (not before the submission), notes and, with Approved, the permit's
// valid until day, which Waiting and Rejected keep as it is. A person not
// submitted is ErrMigrisNotSubmitted. It records employee.migris_updated with what changed
// (nothing changed records nothing) and needs may.Profile.
func (s *Service) UpdateMigris(ctx context.Context, id uuid.UUID, p MigrisParams, who kit.Principal, actor uuid.UUID) (Employee, error) {
	if err := guard(s.rightsOf(ctx, who), actor); err != nil {
		return Employee{}, err
	}
	if err := p.Validate(); err != nil {
		return Employee{}, err
	}
	return s.repo.Update(ctx, id, func(cur Employee) (Employee, []audit.Event, error) {
		if cur.Migris == nil {
			return cur, nil, ErrMigrisNotSubmitted
		}
		if p.RespondedOn != nil && *p.RespondedOn < cur.Migris.SubmittedOn {
			return cur, nil, fieldError("responded_on", "must not be before submitted_on")
		}
		if p.ValidUntil != nil && *p.ValidUntil < cur.Migris.SubmittedOn {
			return cur, nil, fieldError("valid_until", "must not be before submitted_on")
		}
		m := *cur.Migris
		validUntil := m.ValidUntil
		if p.Status == MigrisApproved {
			validUntil = p.ValidUntil
		}
		next := cur
		next.Migris = &Migris{SubmittedOn: m.SubmittedOn, Status: p.Status, RespondedOn: p.RespondedOn, Notes: p.Notes, ValidUntil: validUntil}
		before, after := map[string]any{}, map[string]any{"submitted_on": m.SubmittedOn}
		if p.Status != m.Status {
			before["status"], after["status"] = m.Status, p.Status
		}
		if !eqPtr(p.RespondedOn, m.RespondedOn) {
			before["responded_on"], after["responded_on"] = m.RespondedOn, p.RespondedOn
		}
		if !eqPtr(validUntil, m.ValidUntil) {
			before["valid_until"], after["valid_until"] = m.ValidUntil, validUntil
		}
		if p.Notes != m.Notes {
			after["notes_changed"] = true
		}
		if len(after) == 1 {
			return cur, nil, nil
		}
		now := s.now()
		next.UpdatedAt, next.UpdatedByUserID = now, actor
		ev, err := s.event(actor, EventMigrisUpdated, cur.ID, now, before, after)
		if err != nil {
			return cur, nil, err
		}
		return next, []audit.Event{*ev}, nil
	})
}
