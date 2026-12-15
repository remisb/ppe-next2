package topology

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
)

type fakeRepo struct {
	versions []Version
	events   []audit.Event
	locks    Locks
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

func (f *fakeRepo) draftAt() int {
	return slices.IndexFunc(f.versions, func(v Version) bool { return v.State == Draft })
}

func (f *fakeRepo) Draft(context.Context) (Version, error) {
	if i := f.draftAt(); i >= 0 {
		return f.versions[i], nil
	}
	return Version{}, ErrNoDraft
}

func (f *fakeRepo) StartDraft(ctx context.Context, start func(Version) Version) (Version, error) {
	if i := f.draftAt(); i >= 0 {
		return f.versions[i], nil
	}
	latest, err := f.Latest(ctx)
	if err != nil {
		return Version{}, err
	}
	f.versions = append(f.versions, start(latest))
	return f.versions[len(f.versions)-1], nil
}

func (f *fakeRepo) UpdateDraft(ctx context.Context, m DraftMutation) (Version, error) {
	i := f.draftAt()
	if i < 0 {
		return Version{}, ErrNoDraft
	}
	latest, err := f.Latest(ctx)
	if err != nil {
		return Version{}, err
	}
	if f.locks == nil {
		f.locks = Locks{}
	}
	locks := Locks{}
	for k, v := range f.locks {
		locks[k] = v
	}
	next, evs, err := m(f.versions[i], latest, locks)
	if err != nil {
		return Version{}, err
	}
	f.locks = locks
	f.versions[i], f.events = next, append(f.events, evs...)
	if next.State == Published {
		f.locks = Locks{}
	}
	return next, nil
}

func (f *fakeRepo) Locks(context.Context) (Locks, error) {
	if f.draftAt() < 0 {
		return nil, ErrNoDraft
	}
	out := Locks{}
	for k, v := range f.locks {
		out[k] = v
	}
	return out, nil
}

func (f *fakeRepo) UpdateLocks(_ context.Context, m LockMutation) (Locks, error) {
	i := f.draftAt()
	if i < 0 {
		return nil, ErrNoDraft
	}
	if f.locks == nil {
		f.locks = Locks{}
	}
	cur := Locks{}
	for k, v := range f.locks {
		cur[k] = v
	}
	put, del, evs, err := m(f.versions[i], cur)
	if err != nil {
		return nil, err
	}
	for _, item := range del {
		delete(f.locks, item)
	}
	for _, l := range put {
		f.locks[l.Item] = l
	}
	f.events = append(f.events, evs...)
	return f.Locks(context.Background())
}

func (f *fakeRepo) DeleteDraft(_ context.Context, m func(Version) ([]audit.Event, error)) error {
	i := f.draftAt()
	if i < 0 {
		return ErrNoDraft
	}
	evs, err := m(f.versions[i])
	if err != nil {
		return err
	}
	f.versions, f.events, f.locks = slices.Delete(f.versions, i, i+1), append(f.events, evs...), Locks{}
	return nil
}

type fakePeople [][]Holding

func (p fakePeople) Holdings(context.Context) ([][]Holding, error) { return p, nil }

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

// TestServiceDraft: Edit draft, item edits, Check draft, Publish and Discard
// (ADR 0011 decisions 9 to 13, the handoff's acceptance checks).
func TestServiceDraft(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	tick := func() time.Time { now = now.Add(time.Second); return now }
	actor := uuid.New()
	repo := &fakeRepo{}
	// Two multi-picked Materials, and a holder of Plastic.
	people := fakePeople{
		{{Path: "welding/material", Tag: "black", Record: "r1"}, {Path: "welding/material", Tag: "stainless", Record: "r1"}},
		{{Path: "welding/material", Tag: "plastic", Record: "r2"}},
	}
	svc := NewService(repo, WithClock(tick), WithPeople(people))
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Draft(ctx, actor); !errors.Is(err, ErrNoDraft) {
		t.Fatalf("no draft: %v", err)
	}
	if _, err := svc.StartDraft(ctx, uuid.Nil); !errors.Is(err, ErrInvalidItem) {
		t.Errorf("no actor: %v", err)
	}
	d, err := svc.StartDraft(ctx, actor)
	if err != nil || d.Number != 2 || d.State != Draft || d.Base != 1 || len(d.Changes) != 0 || len(d.Problems) != 0 {
		t.Fatalf("started = %+v, %v", d, err)
	}
	if again, err := svc.StartDraft(ctx, actor); err != nil || again.Number != 2 || len(repo.versions) != 2 {
		t.Errorf("a second Edit draft opens the same draft: %+v, %v", again.Summary, err)
	}
	if _, err := svc.Publish(ctx, d.UpdatedAt, actor); !errors.Is(err, ErrNoChanges) {
		t.Errorf("nothing to publish: %v", err)
	}

	// Material becomes one, Plastic is retired, Grinding is new in Cutting and working.
	material, _ := d.Body.Group("material")
	material.Choice = One
	if d, err = svc.SaveGroup(ctx, material, nil, actor); err != nil {
		t.Fatal(err)
	}
	plastic, _ := d.Body.Tag("plastic")
	plastic.Retired = true
	if d, err = svc.SaveTag(ctx, plastic, nil, actor); err != nil {
		t.Fatal(err)
	}
	if d, err = svc.SaveTag(ctx, Tag{Code: "grinding", Labels: Labels{EN: "Grinding"}}, nil, actor); err != nil {
		t.Fatal(err)
	}
	cutting, _ := d.Body.Group("cutting")
	cutting.Tags = append(cutting.Tags, "grinding")
	if d, err = svc.SaveGroup(ctx, cutting, nil, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveGroup(ctx, Group{Code: "Bad Code", Choice: Many}, nil, actor); !errors.Is(err, ErrInvalidItem) {
		t.Errorf("a bad code: %v", err)
	}
	if _, err := svc.SaveGroup(ctx, Group{Code: "x", Choice: "some"}, nil, actor); !errors.Is(err, ErrInvalidItem) {
		t.Errorf("a bad choice: %v", err)
	}

	byKind := map[string]Change{}
	for _, c := range d.Changes {
		byKind[c.Kind+" "+c.Item] = c
	}
	if c := byKind["rule group:material"]; c.Affected == nil || *c.Affected != 1 || !slices.Equal(c.Fields, []string{"choice"}) {
		t.Errorf("Material one: %+v (one card holds two)", c)
	}
	if c := byKind["retired tag:plastic"]; c.Holders == nil || *c.Holders != 1 {
		t.Errorf("Plastic retired: %+v", c)
	}
	if _, ok := byKind["new tag:grinding"]; !ok {
		t.Errorf("Grinding new: %+v", d.Changes)
	}
	if c := byKind["links group:cutting"]; !slices.Equal(c.Fields, []string{"tags"}) {
		t.Errorf("Cutting's tags: %+v", c)
	}
	if d.CardsToFix == nil || *d.CardsToFix != 1 {
		t.Errorf("cards to fix = %v, want 1 (a retired tag held before stays)", d.CardsToFix)
	}

	// A published item is retired, never deleted; a new one may be.
	if _, err := svc.DeleteTag(ctx, "plastic", nil, actor); !errors.Is(err, ErrPublishedItem) {
		t.Errorf("delete published: %v", err)
	}
	if _, err := svc.DeleteGroup(ctx, "nope", nil, actor); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("delete missing: %v", err)
	}
	if d, err = svc.SaveGroup(ctx, Group{Code: "stray", Labels: Labels{EN: "Stray"}, Choice: Many, Tags: []string{"grinding"}}, nil, actor); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(d.Problems, func(p Problem) bool { return p.Code == ProblemUnreachable && p.Item == "group:stray" }) {
		t.Errorf("Check draft finds the unreachable group: %+v", d.Problems)
	}
	if _, err := svc.Publish(ctx, d.UpdatedAt, actor); !errors.Is(err, ErrNotPublishable) {
		t.Errorf("publish with a problem: %v", err)
	}
	if d, err = svc.DeleteGroup(ctx, "stray", nil, actor); err != nil || len(d.Problems) != 0 {
		t.Fatalf("delete the new group: %+v, %v", d.Problems, err)
	}

	// A group moved on the canvas changes neither the changes nor what Publish needs.
	before := d.UpdatedAt
	if d, err = svc.SaveLayout(ctx, map[string]Point{"material": {X: 700, Y: 380}}, actor); err != nil ||
		!d.UpdatedAt.Equal(before) || d.Body.Layout["material"] != (Point{X: 700, Y: 380}) || len(d.Changes) != 4 {
		t.Fatalf("layout: %+v %v, %v", d.Changes, d.Body.Layout, err)
	}

	// Publish needs the draft as last read.
	if _, err := svc.Publish(ctx, d.UpdatedAt.Add(-time.Second), actor); !errors.Is(err, ErrDraftChanged) {
		t.Errorf("stale publish: %v", err)
	}
	v, err := svc.Publish(ctx, d.UpdatedAt, actor)
	if err != nil || v.Number != 2 || v.State != Published || v.PublishedAt == nil || v.PublishedByUserID == nil || *v.PublishedByUserID != actor {
		t.Fatalf("published = %+v, %v", v.Summary, err)
	}
	if latest, _ := svc.Latest(ctx); latest.Number != 2 {
		t.Errorf("latest = %d", latest.Number)
	}
	if len(repo.events) != 1 || repo.events[0].Event != EventPublished || repo.events[0].EntityType != Entity || repo.events[0].EntityID != AuditEntityID {
		t.Fatalf("events = %+v", repo.events)
	}
	if _, err := svc.Draft(ctx, actor); !errors.Is(err, ErrNoDraft) {
		t.Errorf("no draft after publishing: %v", err)
	}

	// A later draft restores Plastic, then is discarded.
	if d, err = svc.StartDraft(ctx, actor); err != nil || d.Number != 3 {
		t.Fatalf("draft 3: %+v, %v", d.Summary, err)
	}
	plastic, _ = d.Body.Tag("plastic")
	plastic.Retired = false
	if d, err = svc.SaveTag(ctx, plastic, nil, actor); err != nil || len(d.Changes) != 1 || d.Changes[0].Kind != ChangeRestored {
		t.Fatalf("restored: %+v, %v", d.Changes, err)
	}
	if err := svc.Discard(ctx, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Draft(ctx, actor); !errors.Is(err, ErrNoDraft) || len(repo.events) != 2 || repo.events[1].Event != EventDraftDiscarded {
		t.Errorf("discarded: %v, %+v", err, repo.events)
	}
	if err := svc.Discard(ctx, actor); !errors.Is(err, ErrNoDraft) {
		t.Errorf("discard nothing: %v", err)
	}
}

// TestServiceLocks: item locks in the shared draft (ADR 0011 decision 13, Q6):
// one editor's lock keeps the item from another's saves and locks; Take over
// ends it, recorded, and the first editor's next renew or save is refused
// even after the new holder let go; a lapsed lock frees the item; Publish
// clears them.
func TestServiceLocks(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a, b := uuid.New(), uuid.New()
	repo := &fakeRepo{}
	svc := NewService(repo, WithClock(clock))
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lock(ctx, "group:level", nil, a); !errors.Is(err, ErrNoDraft) {
		t.Errorf("no draft: %v", err)
	}
	d, err := svc.StartDraft(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	level, _ := d.Body.Group("level")
	if _, err := svc.Lock(ctx, "group:nope", nil, a); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("no such item: %v", err)
	}

	la, err := svc.Lock(ctx, "group:level", nil, a)
	if err != nil || !la.Mine || la.UserID != a || !la.ExpiresAt.Equal(now.Add(LockTTL)) {
		t.Fatalf("a's lock = %+v, %v", la, err)
	}
	if again, err := svc.Lock(ctx, "group:level", nil, a); err != nil || again.ID != la.ID {
		t.Errorf("a's second tab shares the lock: %+v, %v", again, err)
	}
	if _, err := svc.Lock(ctx, "group:level", nil, b); !errors.Is(err, ErrLocked) {
		t.Errorf("b's lock: %v", err)
	}
	if _, err := svc.SaveGroup(ctx, level, nil, b); !errors.Is(err, ErrLocked) {
		t.Errorf("b's save without a lock: %v", err)
	}
	if v, err := svc.Draft(ctx, b); err != nil || len(v.Locks) != 1 || v.Locks[0].Mine || v.Locks[0].Item != "group:level" || v.Locks[0].ID != uuid.Nil {
		t.Errorf("b sees (another's lock without its id) = %+v, %v", v.Locks, err)
	}
	// A lock is its holder's: another editor presenting its id is refused.
	if _, err := svc.SaveGroup(ctx, level, &la.ID, b); !errors.Is(err, ErrLockLost) {
		t.Errorf("b's save with a's lock: %v", err)
	}
	if _, err := svc.Lock(ctx, "group:level", &la.ID, b); !errors.Is(err, ErrLockLost) {
		t.Errorf("b's renew of a's lock: %v", err)
	}
	now = now.Add(30 * time.Second)
	if l, err := svc.Lock(ctx, "group:level", &la.ID, a); err != nil || !l.RenewedAt.Equal(now) {
		t.Errorf("renew = %+v, %v", l, err)
	}
	bogus := uuid.New()
	if _, err := svc.Lock(ctx, "group:level", &bogus, a); !errors.Is(err, ErrLockLost) {
		t.Errorf("renew another lock: %v", err)
	}

	// b takes over: recorded; a's renew and save are refused, also once b has let go.
	lb, err := svc.TakeOver(ctx, "group:level", b)
	if err != nil || lb.UserID != b || lb.ID == la.ID {
		t.Fatalf("take over = %+v, %v", lb, err)
	}
	if n := len(repo.events); n != 1 || repo.events[0].Event != EventLockTakenOver {
		t.Fatalf("events = %+v", repo.events)
	}
	if _, err := svc.Lock(ctx, "group:level", &la.ID, a); !errors.Is(err, ErrLockLost) {
		t.Errorf("a's renew after Take over: %v", err)
	}
	if _, err := svc.SaveGroup(ctx, level, &la.ID, a); !errors.Is(err, ErrLockLost) {
		t.Errorf("a's save after Take over: %v", err)
	}
	level.Min = 1
	if _, err := svc.SaveGroup(ctx, level, &lb.ID, b); err != nil {
		t.Fatalf("b's save: %v", err)
	}
	if err := svc.Unlock(ctx, "group:level", lb.ID, b); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveGroup(ctx, level, &la.ID, a); !errors.Is(err, ErrLockLost) {
		t.Errorf("a's stale save once b let go: %v", err)
	}
	if _, err := svc.SaveGroup(ctx, level, nil, a); err != nil {
		t.Errorf("a's save without a lock, nobody holding: %v", err)
	}

	// A lapsed lock frees the item; its holder's renew is then refused.
	lt, err := svc.Lock(ctx, "tag:tig", nil, b)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(LockTTL + time.Second)
	if v, _ := svc.Draft(ctx, a); len(v.Locks) != 0 {
		t.Errorf("a lapsed lock is shown: %+v", v.Locks)
	}
	if _, err := svc.Lock(ctx, "tag:tig", nil, a); err != nil {
		t.Errorf("a takes the lapsed item: %v", err)
	}
	if _, err := svc.Lock(ctx, "tag:tig", &lt.ID, b); !errors.Is(err, ErrLockLost) {
		t.Errorf("b's renew of a lapsed lock taken: %v", err)
	}
	if n := len(repo.events); n != 1 {
		t.Errorf("taking a lapsed lock is no Take over: %d events", n)
	}

	// A save without a lock over another's lapsed lock ends it: the sleeper's renew is then refused.
	ls, err := svc.Lock(ctx, "tag:mma", nil, b)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(LockTTL + time.Second)
	mma, _ := v0Tag(t, svc, a, "mma")
	mma.Labels.LT = "MMA"
	if _, err := svc.SaveTag(ctx, mma, nil, a); err != nil {
		t.Fatalf("a's save over b's lapsed lock: %v", err)
	}
	if _, err := svc.Lock(ctx, "tag:mma", &ls.ID, b); !errors.Is(err, ErrLockLost) {
		t.Errorf("b's renew after a saved over its lapsed lock: %v", err)
	}

	// Publish clears the locks.
	v, _ := svc.Draft(ctx, a)
	if _, err := svc.Publish(ctx, v.UpdatedAt, a); err != nil {
		t.Fatal(err)
	}
	if len(repo.locks) != 0 {
		t.Errorf("locks after Publish = %v", repo.locks)
	}
}

// v0Tag is the draft's tag code, as reader reads it.
func v0Tag(t *testing.T, svc *Service, reader uuid.UUID, code string) (Tag, bool) {
	t.Helper()
	d, err := svc.Draft(context.Background(), reader)
	if err != nil {
		t.Fatal(err)
	}
	return d.Body.Tag(code)
}
