package qualification

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/topology"
)

// Topologies is the newest published topology (topology.Service).
type Topologies interface {
	Latest(ctx context.Context) (topology.Version, error)
}

// Service reads and saves a person's qualifications.
type Service struct {
	repo       Repository
	topologies Topologies
	now        func() time.Time
}

// Option configures a Service.
type Option func(*Service)

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// NewService is the qualification service over repo, checking cards against
// topologies' newest published version.
func NewService(repo Repository, topologies Topologies, opts ...Option) *Service {
	s := &Service{repo: repo, topologies: topologies, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
	for _, o := range opts {
		o(s)
	}
	return s
}

// view is c with what version v finds in it, the card's own choices kept.
func view(c Card, v topology.Version) View {
	r := topology.Validate(v.Body, c.Holdings, c.Holdings)
	return View{Card: c, LatestVersion: v.Number, Problems: r.Problems, Warnings: r.Warnings}
}

// Get is a person's card, with what the newest published version finds in it.
func (s *Service) Get(ctx context.Context, employeeID uuid.UUID) (View, error) {
	v, err := s.topologies.Latest(ctx)
	if err != nil {
		return View{}, err
	}
	c, err := s.repo.Get(ctx, employeeID)
	if err != nil {
		return View{}, err
	}
	c.Holdings = sorted(c.Holdings)
	return view(c, v), nil
}

// List is every live person's held tags, for the Employees list (Q3):
// people who hold none are left out, a merged-away record's rows too.
func (s *Service) List(ctx context.Context) ([]Holdings, error) {
	list, err := s.repo.List(ctx)
	if list == nil && err == nil {
		list = []Holdings{}
	}
	for i := range list {
		list[i].Holdings = sorted(list[i].Holdings)
	}
	return list, err
}

// Save replaces a person's choices with holdings (Edit Qualifications…),
// refused with an InvalidError when the newest published version finds a
// problem in them; warnings do not stop it. A choice held before may stay
// though its tag has been retired since (decision 11). The card records the
// version it was saved against, and competence.qualifications_changed what it
// added and removed (nothing when nothing changed).
func (s *Service) Save(ctx context.Context, employeeID uuid.UUID, holdings []topology.Holding, actor uuid.UUID) (View, error) {
	if actor == uuid.Nil {
		return View{}, fmt.Errorf("%w: no acting user", ErrInvalid)
	}
	next, err := normalize(holdings)
	if err != nil {
		return View{}, err
	}
	v, err := s.topologies.Latest(ctx)
	if err != nil {
		return View{}, err
	}
	saved, err := s.repo.Update(ctx, employeeID, func(cur Card) (Card, []audit.Event, error) {
		if r := topology.Validate(v.Body, next, cur.Holdings); !r.OK() {
			return Card{}, nil, &InvalidError{Findings: r.Problems}
		}
		now := s.now()
		out := Card{EmployeeID: employeeID, Holdings: next, TopologyVersion: v.Number, UpdatedAt: &now, UpdatedByUserID: &actor}
		added, removed := diff(cur.Holdings, next)
		if len(added) == 0 && len(removed) == 0 {
			return out, nil, nil
		}
		ev, err := changedEvent(employeeID, actor, now, added, removed, v.Number)
		if err != nil {
			return Card{}, nil, err
		}
		return out, []audit.Event{ev}, nil
	})
	if err != nil {
		return View{}, err
	}
	saved.Holdings = sorted(saved.Holdings)
	return view(saved, v), nil
}
