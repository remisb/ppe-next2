package topology

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
)

// Service reads the topology's versions and edits the one draft, item by
// item, until it is published or discarded (ADR 0011 decisions 9 to 13).
type Service struct {
	repo   Repository
	people People
	now    func() time.Time
}

// Option configures a Service.
type Option func(*Service)

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithPeople gives the service whose cards there are, for a draft's effects.
func WithPeople(p People) Option { return func(s *Service) { s.people = p } }

// NewService is the topology service over repo.
func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Latest is the newest published version: the one the staff app uses
// (ADR 0011 decision 9).
func (s *Service) Latest(ctx context.Context) (Version, error) {
	return s.repo.Latest(ctx)
}

// Versions are every version, newest first, without bodies.
func (s *Service) Versions(ctx context.Context) ([]Summary, error) {
	list, err := s.repo.List(ctx)
	if list == nil && err == nil {
		list = []Summary{}
	}
	return list, err
}

// Version is version n.
func (s *Service) Version(ctx context.Context, n int) (Version, error) {
	if n < 1 {
		return Version{}, ErrNotFound
	}
	return s.repo.Get(ctx, n)
}

// EnsureSeeded writes version 1 (Seed, published, no user) when no version
// exists: migration 0092 seeds it, but a test database emptied with
// TRUNCATE users CASCADE loses it through the actor keys, and the API's
// start-up puts it back, as launcher.EnsureDefaults does its tiles.
func (s *Service) EnsureSeeded(ctx context.Context) error {
	now := s.now()
	_, err := s.repo.Seed(ctx, Version{
		Summary: Summary{Number: 1, State: Published, Note: SeedNote, CreatedAt: now, UpdatedAt: now, PublishedAt: &now},
		Body:    Seed(),
	})
	return err
}

// The audit events of the topology (decision 21): a Publish, with every
// change it makes, and a Discard draft. Edits inside the draft are not
// recorded one by one.
const (
	EventPublished      = "competence.topology_published"
	EventDraftDiscarded = "competence.topology_draft_discarded"
	// Entity is their entity type: the one qualifications topology, whose id is AuditEntityID.
	Entity = "qualifications_topology"
)

// AuditEntityID is the topology's id in the audit log: there is one topology, whose versions are numbered.
var AuditEntityID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("https://workwear.gavort.nl/qualifications-topology"))

// Draft is the draft with what Check draft finds, its changes from the newest
// published version and their effects.
func (s *Service) Draft(ctx context.Context) (DraftView, error) {
	d, err := s.repo.Draft(ctx)
	if err != nil {
		return DraftView{}, err
	}
	latest, err := s.repo.Latest(ctx)
	if err != nil {
		return DraftView{}, err
	}
	return s.view(ctx, d, latest)
}

// view is d as its editors read it, compared with latest.
func (s *Service) view(ctx context.Context, d, latest Version) (DraftView, error) {
	out := DraftView{Version: d, Base: latest.Number, Problems: CheckDraft(d.Body, latest.Body), Changes: Diff(latest.Body, d.Body)}
	if s.people != nil {
		cards, err := s.people.Holdings(ctx)
		if err != nil {
			return DraftView{}, err
		}
		n := effects(latest.Body, d.Body, cards, out.Changes)
		out.CardsToFix = &n
	}
	return out, nil
}

// StartDraft is Edit draft: the draft, started from the newest published
// version when there is none (one shared draft, decision 9).
func (s *Service) StartDraft(ctx context.Context, actor uuid.UUID) (DraftView, error) {
	if actor == uuid.Nil {
		return DraftView{}, fmt.Errorf("%w: no acting user", ErrInvalidItem)
	}
	now := s.now()
	if _, err := s.repo.StartDraft(ctx, func(latest Version) Version {
		return Version{
			Summary: Summary{Number: latest.Number + 1, State: Draft, CreatedAt: now, CreatedByUserID: &actor, UpdatedAt: now, UpdatedByUserID: &actor},
			Body:    latest.Body.clone(),
		}
	}); err != nil {
		return DraftView{}, err
	}
	return s.Draft(ctx)
}

// edit applies change to the draft's body, under its lock.
func (s *Service) edit(ctx context.Context, actor uuid.UUID, change func(draft, latest Topology) (Topology, error)) (DraftView, error) {
	if actor == uuid.Nil {
		return DraftView{}, fmt.Errorf("%w: no acting user", ErrInvalidItem)
	}
	var latest Version
	d, err := s.repo.UpdateDraft(ctx, func(cur, l Version) (Version, []audit.Event, error) {
		body, err := change(cur.Body, l.Body)
		if err != nil {
			return Version{}, nil, err
		}
		latest = l
		cur.Body = body
		cur.UpdatedAt, cur.UpdatedByUserID = s.now(), &actor
		return cur, nil, nil
	})
	if err != nil {
		return DraftView{}, err
	}
	return s.view(ctx, d, latest)
}

// SaveGroup saves g in the draft, a new group when its code is new.
func (s *Service) SaveGroup(ctx context.Context, g Group, actor uuid.UUID) (DraftView, error) {
	return s.edit(ctx, actor, func(d, _ Topology) (Topology, error) { return PutGroup(d, g) })
}

// SaveTag saves x in the draft, a new tag when its code is new.
func (s *Service) SaveTag(ctx context.Context, x Tag, actor uuid.UUID) (DraftView, error) {
	return s.edit(ctx, actor, func(d, _ Topology) (Topology, error) { return PutTag(d, x) })
}

// SaveLayout saves where groups sit on the canvas (Q5b). It is no change of
// the rules: it changes neither the draft's changes nor its updated_at, so a
// group moved while someone reviews Publish… does not make their Publish stale.
func (s *Service) SaveLayout(ctx context.Context, places map[string]Point, actor uuid.UUID) (DraftView, error) {
	if actor == uuid.Nil {
		return DraftView{}, fmt.Errorf("%w: no acting user", ErrInvalidItem)
	}
	var latest Version
	d, err := s.repo.UpdateDraft(ctx, func(cur, l Version) (Version, []audit.Event, error) {
		body, err := PutLayout(cur.Body, places)
		if err != nil {
			return Version{}, nil, err
		}
		latest = l
		cur.Body = body
		return cur, nil, nil
	})
	if err != nil {
		return DraftView{}, err
	}
	return s.view(ctx, d, latest)
}

// DeleteGroup deletes a group new in the draft; a published one is retired instead.
func (s *Service) DeleteGroup(ctx context.Context, code string, actor uuid.UUID) (DraftView, error) {
	return s.edit(ctx, actor, func(d, latest Topology) (Topology, error) {
		if _, ok := latest.Group(code); ok {
			return d, ErrPublishedItem
		}
		return DeleteGroup(d, code)
	})
}

// DeleteTag deletes a tag new in the draft; a published one is retired instead.
func (s *Service) DeleteTag(ctx context.Context, code string, actor uuid.UUID) (DraftView, error) {
	return s.edit(ctx, actor, func(d, latest Topology) (Topology, error) {
		if _, ok := latest.Tag(code); ok {
			return d, ErrPublishedItem
		}
		return DeleteTag(d, code)
	})
}

// Publish publishes the draft as its editor last read it (seen, its
// updated_at): Check draft passes and it changes something, both checked
// again under the draft's lock; competence.topology_published records the
// changes and their effects. People's choices are not touched (decision 10).
func (s *Service) Publish(ctx context.Context, seen time.Time, actor uuid.UUID) (Version, error) {
	if actor == uuid.Nil {
		return Version{}, fmt.Errorf("%w: no acting user", ErrInvalidItem)
	}
	var cards [][]Holding
	if s.people != nil {
		var err error
		if cards, err = s.people.Holdings(ctx); err != nil {
			return Version{}, err
		}
	}
	return s.repo.UpdateDraft(ctx, func(cur, latest Version) (Version, []audit.Event, error) {
		if !cur.UpdatedAt.Equal(seen) {
			return Version{}, nil, ErrDraftChanged
		}
		if problems := CheckDraft(cur.Body, latest.Body); len(problems) > 0 {
			return Version{}, nil, &NotPublishableError{Problems: problems}
		}
		changes := Diff(latest.Body, cur.Body)
		if len(changes) == 0 {
			return Version{}, nil, ErrNoChanges
		}
		after := map[string]any{"version": cur.Number, "changes": changes}
		if s.people != nil {
			after["cards_to_fix"] = effects(latest.Body, cur.Body, cards, changes)
		}
		now := s.now()
		ev, err := audit.New(uuid.New(), &actor, EventPublished, Entity, AuditEntityID, now, map[string]any{"version": latest.Number}, after)
		if err != nil {
			return Version{}, nil, err
		}
		cur.State, cur.PublishedAt, cur.PublishedByUserID = Published, &now, &actor
		cur.UpdatedAt, cur.UpdatedByUserID = now, &actor
		return cur, []audit.Event{ev}, nil
	})
}

// Discard deletes the draft; competence.topology_draft_discarded records
// what it held: its number and changes.
func (s *Service) Discard(ctx context.Context, actor uuid.UUID) error {
	if actor == uuid.Nil {
		return fmt.Errorf("%w: no acting user", ErrInvalidItem)
	}
	latest, err := s.repo.Latest(ctx)
	if err != nil && !errors.Is(err, ErrNonePublished) {
		return err
	}
	return s.repo.DeleteDraft(ctx, func(d Version) ([]audit.Event, error) {
		ev, err := audit.New(uuid.New(), &actor, EventDraftDiscarded, Entity, AuditEntityID, s.now(),
			map[string]any{"version": d.Number, "changes": Diff(latest.Body, d.Body)}, nil)
		if err != nil {
			return nil, err
		}
		return []audit.Event{ev}, nil
	})
}
