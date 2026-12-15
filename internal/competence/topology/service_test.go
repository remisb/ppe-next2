package topology

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepo struct {
	versions []Version
}

func (f *fakeRepo) Latest(context.Context) (Version, error) {
	for i := len(f.versions) - 1; i >= 0; i-- {
		if f.versions[i].State == Published {
			return f.versions[i], nil
		}
	}
	return Version{}, ErrNonePublished
}

func (f *fakeRepo) List(context.Context) ([]Summary, error) {
	if len(f.versions) == 0 {
		return nil, nil
	}
	out := []Summary{}
	for i := len(f.versions) - 1; i >= 0; i-- {
		out = append(out, f.versions[i].Summary)
	}
	return out, nil
}

func (f *fakeRepo) Get(_ context.Context, n int) (Version, error) {
	for _, v := range f.versions {
		if v.Number == n {
			return v, nil
		}
	}
	return Version{}, ErrNotFound
}

func (f *fakeRepo) Seed(_ context.Context, v Version) (bool, error) {
	if len(f.versions) > 0 {
		return false, nil
	}
	f.versions = append(f.versions, v)
	return true, nil
}

func TestService(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := NewService(repo, WithClock(func() time.Time { return now }))

	if list, err := svc.Versions(ctx); err != nil || list == nil || len(list) != 0 {
		t.Errorf("no versions: %v, %v (want [], not null)", list, err)
	}
	if _, err := svc.Latest(ctx); !errors.Is(err, ErrNonePublished) {
		t.Errorf("Latest err = %v", err)
	}
	if _, err := svc.Version(ctx, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("Version(0) err = %v", err)
	}
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := svc.Latest(ctx)
	if err != nil || v.Number != 1 || v.State != Published || v.Note != SeedNote || v.PublishedAt == nil || !v.PublishedAt.Equal(now) {
		t.Fatalf("seeded = %+v, %v", v.Summary, err)
	}
	if len(v.Body.Groups) == 0 || v.CreatedByUserID != nil {
		t.Errorf("seeded body or author wrong: %+v", v.Summary)
	}
}
