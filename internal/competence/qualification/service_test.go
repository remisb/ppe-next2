package qualification

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/competence/topology"
)

type fakeTopologies struct{ v topology.Version }

func (f *fakeTopologies) Latest(context.Context) (topology.Version, error) { return f.v, nil }

type fakeRepo struct {
	cards  map[uuid.UUID]Card
	events []audit.Event
}

func (f *fakeRepo) Get(_ context.Context, id uuid.UUID) (Card, error) {
	c, ok := f.cards[id]
	if !ok {
		return Card{}, ErrNotFound
	}
	return c, nil
}

func (f *fakeRepo) List(context.Context) ([]Holdings, error) { return nil, nil }

func (f *fakeRepo) Update(ctx context.Context, id uuid.UUID, m Mutation) (Card, error) {
	cur, err := f.Get(ctx, id)
	if err != nil {
		return Card{}, err
	}
	next, evs, err := m(cur)
	if err != nil {
		return Card{}, err
	}
	f.cards[id] = next
	f.events = append(f.events, evs...)
	return next, nil
}

func holdingsOf(hs ...topology.Holding) []topology.Holding { return hs }

var (
	pfMain  = topology.Holding{Path: "positions", Tag: "pipefitter", Role: topology.RoleMain}
	pfLevel = topology.Holding{Path: "positions/pipefitter/level", Tag: "l1"}
)

func TestSave(t *testing.T) {
	ctx := context.Background()
	person, actor := uuid.New(), uuid.New()
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	tops := &fakeTopologies{v: topology.Version{Summary: topology.Summary{Number: 1}, Body: topology.Seed()}}
	repo := &fakeRepo{cards: map[uuid.UUID]Card{person: {EmployeeID: person, Holdings: []topology.Holding{}}}}
	svc := NewService(repo, tops, WithClock(func() time.Time { return now }))

	v, err := svc.Save(ctx, person, holdingsOf(pfMain, pfLevel), actor)
	if err != nil || v.TopologyVersion != 1 || v.LatestVersion != 1 || len(v.Holdings) != 2 || len(v.Problems) != 0 || len(v.Warnings) != 0 {
		t.Fatalf("save = %+v, %v", v, err)
	}
	if len(repo.events) != 1 || repo.events[0].Event != EventChanged || repo.events[0].EntityID != person {
		t.Fatalf("events = %+v", repo.events)
	}
	if _, err := svc.Save(ctx, person, holdingsOf(pfLevel, pfMain), actor); err != nil || len(repo.events) != 1 {
		t.Errorf("the same choices again: %v, %d events (want no new one)", err, len(repo.events))
	}

	// Steel Fitter without a Main among the positions is refused, with the problem.
	_, err = svc.Save(ctx, person, holdingsOf(topology.Holding{Path: "positions", Tag: "steel_fitter", Role: topology.RoleAdditional}), actor)
	var invalid *InvalidError
	if !errors.Is(err, ErrInvalid) || !errors.As(err, &invalid) || !slices.ContainsFunc(invalid.Findings, func(f topology.Finding) bool { return f.Code == topology.FindingMainMissing }) {
		t.Fatalf("no Main: %v", err)
	}
	// No position saves, with its warning.
	if v, err := svc.Save(ctx, person, nil, actor); err != nil || len(v.Holdings) != 0 || len(v.Warnings) != 1 || v.Warnings[0].Code != topology.FindingNoPosition {
		t.Fatalf("no position: %+v, %v", v, err)
	}

	for _, bad := range [][]topology.Holding{
		{{Path: "Positions", Tag: "pipefitter", Role: topology.RoleMain}},
		{{Path: "welding/process", Tag: "tig", Record: "not-an-id"}},
		{{Path: "positions", Tag: "pipefitter", Role: "boss"}},
	} {
		if _, err := svc.Save(ctx, person, bad, actor); !errors.Is(err, ErrInvalid) {
			t.Errorf("Save(%+v) err = %v", bad, err)
		}
	}
	if _, err := svc.Save(ctx, person, nil, uuid.Nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("no actor: %v", err)
	}
	if _, err := svc.Save(ctx, uuid.New(), nil, actor); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown person: %v", err)
	}
}

// A tag retired after it was chosen stays; one newly chosen is refused. A
// rule tightened since the last save shows on the card and is asked to be
// fixed at the next save (decisions 10 and 11).
func TestNewerVersions(t *testing.T) {
	ctx := context.Background()
	person, actor := uuid.New(), uuid.New()
	rec := uuid.NewString()
	weld := holdingsOf(pfMain,
		topology.Holding{Path: "welding/process", Tag: "mig_mag", Record: rec},
		topology.Holding{Path: "welding/scope", Tag: "pipe", Record: rec},
		topology.Holding{Path: "welding/material", Tag: "black", Record: rec},
		topology.Holding{Path: "welding/material", Tag: "plastic", Record: rec})
	tops := &fakeTopologies{v: topology.Version{Summary: topology.Summary{Number: 1}, Body: topology.Seed()}}
	repo := &fakeRepo{cards: map[uuid.UUID]Card{person: {EmployeeID: person, Holdings: []topology.Holding{}}}}
	svc := NewService(repo, tops)
	if _, err := svc.Save(ctx, person, weld, actor); err != nil {
		t.Fatal(err)
	}

	v2 := topology.Seed()
	for i := range v2.Tags {
		if v2.Tags[i].Code == "plastic" {
			v2.Tags[i].Retired = true
		}
	}
	for i := range v2.Groups {
		if v2.Groups[i].Code == "material" {
			v2.Groups[i].Choice = topology.One
		}
	}
	tops.v = topology.Version{Summary: topology.Summary{Number: 2}, Body: v2}

	v, err := svc.Get(ctx, person)
	if err != nil || v.TopologyVersion != 1 || v.LatestVersion != 2 || len(v.Problems) != 1 || v.Problems[0].Code != topology.FindingTooMany {
		t.Fatalf("Get after version 2 = %+v, %v", v, err)
	}
	if _, err := svc.Save(ctx, person, weld, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("saving two materials in a group made one: %v", err)
	}
	keepPlastic := weld[:4:4]
	keepPlastic = append(keepPlastic[:3:3], topology.Holding{Path: "welding/material", Tag: "plastic", Record: rec})
	if v, err := svc.Save(ctx, person, keepPlastic, actor); err != nil || v.TopologyVersion != 2 || len(v.Problems) != 0 {
		t.Errorf("keeping the retired Plastic alone: %+v, %v", v, err)
	}
	if _, err := svc.Save(ctx, person, keepPlastic[:3], actor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Save(ctx, person, keepPlastic, actor); !errors.Is(err, ErrInvalid) {
		t.Errorf("choosing the retired Plastic again: %v", err)
	}
}
