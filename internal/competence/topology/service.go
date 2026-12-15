package topology

import (
	"context"
	"time"
)

// Service reads the topology's versions (ADR 0011). Editing a draft and
// publishing it come with slice Q5.
type Service struct {
	repo Repository
	now  func() time.Time
}

// Option configures a Service.
type Option func(*Service)

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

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
