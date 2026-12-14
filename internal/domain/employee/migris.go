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
// profile (FieldProfile). Dates are ISO (YYYY-MM-DD). Only a candidate, a
// person not employed yet, is submitted or updated (WARE-71); once they are
// employed their submission stays, and the app no longer shows it.
type Migris struct {
	// SubmittedOn is the day the documents were submitted.
	SubmittedOn string `json:"submitted_on"`
	// Status is Migris's answer: waiting until one is recorded.
	Status MigrisStatus `json:"status"`
	// RespondedOn is the day Migris answered, if recorded.
	RespondedOn *string `json:"responded_on"`
	Notes       string  `json:"notes"`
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
// (optional) and notes.
type MigrisParams struct {
	Status      MigrisStatus
	RespondedOn *string
	Notes       string
}

// Validate trims the notes and makes a blank day nil, then checks the status,
// the day's shape and the notes' length.
func (p *MigrisParams) Validate() error {
	p.RespondedOn = blankToNil(p.RespondedOn)
	p.Notes = strings.TrimSpace(p.Notes)
	switch {
	case !p.Status.Valid():
		return fieldError("status", "must be waiting, approved or rejected")
	// Characters, as the form's maxLength and the CHECK count them: a Russian note is two bytes a letter.
	case utf8.RuneCountInString(p.Notes) > maxNotesLen:
		return fieldError("notes", "is too long")
	}
	return checkDate("responded_on", p.RespondedOn)
}

// migrisJSON is a submission as the events record it: never the notes.
type migrisJSON struct {
	SubmittedOn string       `json:"submitted_on"`
	Status      MigrisStatus `json:"status"`
	RespondedOn *string      `json:"responded_on"`
}

func migrisOf(m *Migris) *migrisJSON {
	if m == nil {
		return nil
	}
	return &migrisJSON{SubmittedOn: m.SubmittedOn, Status: m.Status, RespondedOn: m.RespondedOn}
}

// SubmitMigris records that the person's documents were submitted to Migris
// on submittedOn: the status becomes waiting, and an earlier answer, its day
// and notes are cleared (a new submission, after a rejection, say). Anyone
// but a candidate is ErrMigrisNotCandidate. It records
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
		if cur.Status != StatusCandidate {
			return cur, nil, ErrMigrisNotCandidate
		}
		now := s.now()
		next := cur
		next.Migris = &Migris{SubmittedOn: *day, Status: MigrisWaiting}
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
// it came (not before the submission) and notes. Anyone but a candidate is
// ErrMigrisNotCandidate, a candidate not submitted ErrMigrisNotSubmitted. It records employee.migris_updated with what changed
// (nothing changed records nothing) and needs may.Profile.
func (s *Service) UpdateMigris(ctx context.Context, id uuid.UUID, p MigrisParams, who kit.Principal, actor uuid.UUID) (Employee, error) {
	if err := guard(s.rightsOf(ctx, who), actor); err != nil {
		return Employee{}, err
	}
	if err := p.Validate(); err != nil {
		return Employee{}, err
	}
	return s.repo.Update(ctx, id, func(cur Employee) (Employee, []audit.Event, error) {
		if cur.Status != StatusCandidate {
			return cur, nil, ErrMigrisNotCandidate
		}
		if cur.Migris == nil {
			return cur, nil, ErrMigrisNotSubmitted
		}
		if p.RespondedOn != nil && *p.RespondedOn < cur.Migris.SubmittedOn {
			return cur, nil, fieldError("responded_on", "must not be before submitted_on")
		}
		m := *cur.Migris
		next := cur
		next.Migris = &Migris{SubmittedOn: m.SubmittedOn, Status: p.Status, RespondedOn: p.RespondedOn, Notes: p.Notes}
		before, after := map[string]any{}, map[string]any{"submitted_on": m.SubmittedOn}
		if p.Status != m.Status {
			before["status"], after["status"] = m.Status, p.Status
		}
		if !eqPtr(p.RespondedOn, m.RespondedOn) {
			before["responded_on"], after["responded_on"] = m.RespondedOn, p.RespondedOn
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
