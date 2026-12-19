package employee

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/audit"
)

// The employments' audit events, on the employee (docs/specs/employee-service.md,
// "Employment"). Each names the period (employment_id) and its company.
const (
	// EventEmployed: a period opened (Add New Employee for an employee, Employ,
	// Move to Another Company); after is its company and first day.
	EventEmployed = "employee.employed"
	// EventEmploymentChanged: a period's company or dates edited, before and after.
	EventEmploymentChanged = "employee.employment_changed"
	// EventEmploymentEnded: an open period ended (End Employment, Move to
	// Another Company); after is its last day.
	EventEmploymentEnded = "employee.employment_ended"
	// EventEmploymentRemoved: a period entered by mistake removed; before is it.
	EventEmploymentRemoved = "employee.employment_removed"
)

// Companies answers whether a company is live, and its name and internal
// code (Companies, docs/specs/company-service.md); adapted in cmd/api.
type Companies interface {
	Company(ctx context.Context, id uuid.UUID) (c CompanyRef, ok bool, err error)
}

// company is the live company's name and code, or ErrCompanyNotFound.
func (s *Service) company(ctx context.Context, id uuid.UUID) (CompanyRef, error) {
	if s.companies == nil {
		return CompanyRef{}, ErrCompanyNotFound
	}
	c, ok, err := s.companies.Company(ctx, id)
	switch {
	case err != nil:
		return CompanyRef{}, err
	case !ok:
		return CompanyRef{}, ErrCompanyNotFound
	}
	return c, nil
}

// periodJSON is a period as its events record it.
type periodJSON struct {
	EmploymentID uuid.UUID `json:"employment_id"`
	CompanyID    uuid.UUID `json:"company_id"`
	Company      string    `json:"company"`
	StartedOn    *string   `json:"started_on"`
	EndedOn      *string   `json:"ended_on"`
}

func periodOf(m Employment) periodJSON {
	return periodJSON{EmploymentID: m.ID, CompanyID: m.CompanyID, Company: m.CompanyName, StartedOn: m.StartedOn, EndedOn: m.EndedOn}
}

// employ builds a new open period of e at p's company and its event.
func (s *Service) employ(ctx context.Context, e Employee, p EmployParams, actor uuid.UUID, now time.Time) (Employment, audit.Event, error) {
	c, err := s.company(ctx, p.CompanyID)
	if err != nil {
		return Employment{}, audit.Event{}, err
	}
	job := Employment{
		ID: s.newID(), EmployeeID: e.ID, CompanyID: p.CompanyID, CompanyName: c.Name, CompanyCode: c.Code, StartedOn: p.StartedOn,
		CreatedAt: now, UpdatedAt: now, CreatedByUserID: actor, UpdatedByUserID: actor,
	}
	ev, err := s.event(actor, EventEmployed, e.ID, now, nil, periodOf(job))
	if err != nil {
		return Employment{}, audit.Event{}, err
	}
	return job, *ev, nil
}

// checkOverlap refuses job when it shares days with another of jobs at its company.
func checkOverlap(job Employment, jobs []Employment) error {
	for _, o := range jobs {
		if o.ID != job.ID && overlaps(job, o) {
			return fmt.Errorf("%w: %s %s–%s", ErrOverlap, o.CompanyName, dateOr(o.StartedOn, "…"), dateOr(o.EndedOn, "…"))
		}
	}
	return nil
}

func dateOr(d *string, none string) string {
	if d == nil {
		return none
	}
	return *d
}

// find is the live period id among jobs.
func find(jobs []Employment, id uuid.UUID) (Employment, error) {
	for _, m := range jobs {
		if m.ID == id {
			return m, nil
		}
	}
	return Employment{}, ErrEmploymentNotFound
}

// guard is what every employment change checks first.
func guard(may rights, actor uuid.UUID) error {
	if actor == uuid.Nil {
		return fieldError("actor", "is required")
	}
	if !may.Profile {
		return ErrNotPermitted
	}
	return nil
}

// Employ opens a period at p's company, recording employee.employed. A person
// may be employed by several companies at once (WARE-88): only an open period
// at the same company refuses (ErrEmployed). With p.EndCurrent (Move to
// Another Company) the open period p.From, or the only open one when From is
// left out, is ended on p.StartedOn first (employee.employment_ended); with
// several open, From is required. The new period must not overlap another at
// its company. It needs may.Profile.
func (s *Service) Employ(ctx context.Context, id uuid.UUID, p EmployParams, who kit.Principal, actor uuid.UUID) (Employee, error) {
	may := s.rightsOf(ctx, who)
	if err := guard(may, actor); err != nil {
		return Employee{}, err
	}
	if err := p.Validate(); err != nil {
		return Employee{}, err
	}
	e, err := s.repo.UpdateEmployments(ctx, id, func(cur Employee, jobs []Employment) ([]Employment, []audit.Event, error) {
		now := s.now()
		var writes []Employment
		var evs []audit.Event
		others := jobs
		if p.EndCurrent {
			m, ok, err := moveSource(jobs, p.From)
			if err != nil {
				return nil, nil, err
			}
			if ok {
				if m.StartedOn != nil && *p.StartedOn < *m.StartedOn {
					return nil, nil, fieldError("started_on", "must not be before the current employment's start")
				}
				ended, ev, err := s.end(cur.ID, m, *p.StartedOn, actor, now)
				if err != nil {
					return nil, nil, err
				}
				others = make([]Employment, 0, len(jobs))
				for _, o := range jobs {
					if o.ID == m.ID {
						o = ended
					}
					others = append(others, o)
				}
				writes, evs = append(writes, ended), append(evs, ev)
			}
		}
		for _, o := range others {
			if o.Open() && o.CompanyID == p.CompanyID {
				return nil, nil, fmt.Errorf("%w at %s", ErrEmployed, o.CompanyName)
			}
		}
		job, ev, err := s.employ(ctx, cur, p, actor, now)
		if err != nil {
			return nil, nil, err
		}
		if err := checkOverlap(job, others); err != nil {
			return nil, nil, err
		}
		return append(writes, job), append(evs, ev), nil
	})
	if err != nil {
		return Employee{}, err
	}
	return s.withEmployments(ctx, e)
}

// moveSource is the open period Move to Another Company ends: from, else the
// only open one. ok is false when none is open (Move then only employs).
func moveSource(jobs []Employment, from *uuid.UUID) (m Employment, ok bool, err error) {
	if from != nil {
		if m, err = find(jobs, *from); err != nil {
			return Employment{}, false, err
		}
		if !m.Open() {
			return Employment{}, false, ErrEnded
		}
		return m, true, nil
	}
	for _, o := range jobs {
		if !o.Open() {
			continue
		}
		if ok {
			return Employment{}, false, fieldError("from_employment_id", "is required: the employee is employed by several companies")
		}
		m, ok = o, true
	}
	return m, ok, nil
}

// end is m ended on day, with its event.
func (s *Service) end(employeeID uuid.UUID, m Employment, day string, actor uuid.UUID, now time.Time) (Employment, audit.Event, error) {
	if m.StartedOn != nil && day < *m.StartedOn {
		return Employment{}, audit.Event{}, fieldError("ended_on", "must not be before started_on")
	}
	next := m
	next.EndedOn, next.UpdatedAt, next.UpdatedByUserID = &day, now, actor
	ev, err := s.event(actor, EventEmploymentEnded, employeeID, now, nil, periodOf(next))
	if err != nil {
		return Employment{}, audit.Event{}, err
	}
	return next, *ev, nil
}

// EndEmployment ends the open period jobID on endedOn (the day the employee
// left), recording employee.employment_ended; the employee becomes a former
// employee unless employed by another company too. An ended period is
// ErrEnded. It needs may.Profile.
func (s *Service) EndEmployment(ctx context.Context, id, jobID uuid.UUID, endedOn string, who kit.Principal, actor uuid.UUID) (Employee, error) {
	may := s.rightsOf(ctx, who)
	if err := guard(may, actor); err != nil {
		return Employee{}, err
	}
	day := &endedOn
	if day = blankToNil(day); day == nil {
		return Employee{}, fieldError("ended_on", "is required")
	}
	if err := checkDate("ended_on", day); err != nil {
		return Employee{}, err
	}
	e, err := s.repo.UpdateEmployments(ctx, id, func(cur Employee, jobs []Employment) ([]Employment, []audit.Event, error) {
		m, err := find(jobs, jobID)
		if err != nil {
			return nil, nil, err
		}
		if !m.Open() {
			return nil, nil, ErrEnded
		}
		ended, ev, err := s.end(cur.ID, m, *day, actor, s.now())
		if err != nil {
			return nil, nil, err
		}
		return []Employment{ended}, []audit.Event{ev}, nil
	})
	if err != nil {
		return Employee{}, err
	}
	return s.withEmployments(ctx, e)
}

// UpdateEmployment replaces period jobID's company and dates (correcting a
// mistake), recording employee.employment_changed with what changed. Opening
// an ended period while another at its company is open is ErrEmployed; the
// period must not overlap another at its company. It needs may.Profile.
func (s *Service) UpdateEmployment(ctx context.Context, id, jobID uuid.UUID, p EmploymentParams, who kit.Principal, actor uuid.UUID) (Employee, error) {
	may := s.rightsOf(ctx, who)
	if err := guard(may, actor); err != nil {
		return Employee{}, err
	}
	if err := p.Validate(); err != nil {
		return Employee{}, err
	}
	e, err := s.repo.UpdateEmployments(ctx, id, func(cur Employee, jobs []Employment) ([]Employment, []audit.Event, error) {
		m, err := find(jobs, jobID)
		if err != nil {
			return nil, nil, err
		}
		next := m
		next.CompanyID, next.StartedOn, next.EndedOn = p.CompanyID, p.StartedOn, p.EndedOn
		if next.CompanyID != m.CompanyID {
			c, err := s.company(ctx, next.CompanyID)
			if err != nil {
				return nil, nil, err
			}
			next.CompanyName, next.CompanyCode = c.Name, c.Code
		}
		if next.CompanyID == m.CompanyID && eqPtr(next.StartedOn, m.StartedOn) && eqPtr(next.EndedOn, m.EndedOn) {
			return nil, nil, nil
		}
		if next.Open() {
			for _, o := range jobs {
				if o.ID != m.ID && o.Open() && o.CompanyID == next.CompanyID {
					return nil, nil, fmt.Errorf("%w at %s", ErrEmployed, o.CompanyName)
				}
			}
		}
		if err := checkOverlap(next, jobs); err != nil {
			return nil, nil, err
		}
		now := s.now()
		next.UpdatedAt, next.UpdatedByUserID = now, actor
		before, after := map[string]any{"employment_id": m.ID}, map[string]any{"employment_id": m.ID}
		if next.CompanyID != m.CompanyID {
			before["company_id"], after["company_id"] = m.CompanyID, next.CompanyID
			before["company"], after["company"] = m.CompanyName, next.CompanyName
		} else {
			after["company"] = m.CompanyName
		}
		if !eqPtr(next.StartedOn, m.StartedOn) {
			before["started_on"], after["started_on"] = m.StartedOn, next.StartedOn
		}
		if !eqPtr(next.EndedOn, m.EndedOn) {
			before["ended_on"], after["ended_on"] = m.EndedOn, next.EndedOn
		}
		ev, err := s.event(actor, EventEmploymentChanged, cur.ID, now, before, after)
		if err != nil {
			return nil, nil, err
		}
		return []Employment{next}, []audit.Event{*ev}, nil
	})
	if err != nil {
		return Employee{}, err
	}
	return s.withEmployments(ctx, e)
}

// RemoveEmployment removes period jobID, entered by mistake (a soft delete),
// recording employee.employment_removed. Removing the only period makes the
// person a candidate again. It needs may.Profile.
func (s *Service) RemoveEmployment(ctx context.Context, id, jobID uuid.UUID, who kit.Principal, actor uuid.UUID) (Employee, error) {
	may := s.rightsOf(ctx, who)
	if err := guard(may, actor); err != nil {
		return Employee{}, err
	}
	e, err := s.repo.UpdateEmployments(ctx, id, func(cur Employee, jobs []Employment) ([]Employment, []audit.Event, error) {
		m, err := find(jobs, jobID)
		if err != nil {
			return nil, nil, err
		}
		now := s.now()
		next := m
		next.DeletedAt, next.DeletedByUserID = &now, &actor
		next.UpdatedAt, next.UpdatedByUserID = now, actor
		ev, err := s.event(actor, EventEmploymentRemoved, cur.ID, now, periodOf(m), nil)
		if err != nil {
			return nil, nil, err
		}
		return []Employment{next}, []audit.Event{*ev}, nil
	})
	if err != nil {
		return Employee{}, err
	}
	return s.withEmployments(ctx, e)
}

// withEmployments is e with its live employments, as Get answers.
func (s *Service) withEmployments(ctx context.Context, e Employee) (Employee, error) {
	jobs, err := s.repo.Employments(ctx, e.ID)
	if err != nil {
		return Employee{}, err
	}
	e.Employments = jobs
	return e, nil
}
