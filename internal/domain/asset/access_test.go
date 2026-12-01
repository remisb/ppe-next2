package asset

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"
)

// reader is a user holding actions, as the access token carries them.
func reader(actions ...kit.Action) kit.Principal {
	id := uuid.New()
	return kit.Principal{Kind: kit.PrincipalUser, ID: id, UserID: id, Tenant: kit.DefaultTenant, Caps: kit.CapsFull, Actions: actions}
}

// all sees every asset, as a reader with asset.sim.read and
// asset.equipment.read does.
var all = reader(ActionSIMRead, ActionEquipmentRead)

func TestSight(t *testing.T) {
	ctx := context.Background()
	s := NewService(nil)
	sims := reader(ActionSIMRead)
	if !s.sees(ctx, sims, KindSIM) || s.sees(ctx, sims, KindEquipment) || !slices.Equal(s.seenKinds(ctx, sims), []Kind{KindSIM}) {
		t.Errorf("without equipment: sees %v", s.seenKinds(ctx, sims))
	}
	if !errors.Is(s.MaySee(ctx, sims, KindEquipment), ErrNotPermitted) || s.MaySee(ctx, sims, KindSIM) != nil {
		t.Error("without equipment: MaySee")
	}
	if !s.sees(ctx, all, KindEquipment) || !slices.Equal(s.seenKinds(ctx, all), []Kind{KindSIM, KindEquipment}) || s.MaySee(ctx, all, KindEquipment) != nil {
		t.Errorf("with equipment: sees %v", s.seenKinds(ctx, all))
	}
	// Without asset.sim.read, SIM cards are refused as equipment is without
	// asset.equipment.read; a kind that does not exist is left to validation.
	equipment := reader(ActionEquipmentRead)
	if s.sees(ctx, equipment, KindSIM) || !slices.Equal(s.seenKinds(ctx, equipment), []Kind{KindEquipment}) || !errors.Is(s.MaySee(ctx, equipment, KindSIM), ErrSIMsNotPermitted) {
		t.Errorf("without SIMs: sees %v", s.seenKinds(ctx, equipment))
	}
	if none := reader(); len(s.seenKinds(ctx, none)) != 0 || s.MaySee(ctx, none, "PHONE") != nil {
		t.Errorf("no sight: sees %v", s.seenKinds(ctx, none))
	}
}

// Changing a SIM takes asset.sim.write, an equipment item asset.equipment.write.
func TestRights(t *testing.T) {
	ctx := context.Background()
	s := NewService(nil)
	for _, c := range []struct {
		may       []kit.Action
		sim, item bool
	}{
		{nil, false, false},
		{[]kit.Action{ActionSIMWrite}, true, false},
		{[]kit.Action{ActionEquipmentWrite}, false, true},
		{[]kit.Action{ActionSIMWrite, ActionEquipmentWrite}, true, true},
	} {
		who := reader(c.may...)
		if got := s.MayChange(ctx, who, KindSIM) == nil; got != c.sim {
			t.Errorf("%v: may change a SIM = %v", c.may, got)
		}
		if got := s.MayChange(ctx, who, KindEquipment) == nil; got != c.item {
			t.Errorf("%v: may change an item = %v", c.may, got)
		}
		if err := s.MayChange(ctx, who, KindSIM); err != nil && !errors.Is(err, ErrMayNotChange) {
			t.Errorf("%v: %v, want ErrMayNotChange", c.may, err)
		}
	}
}

// Equipment & Furniture, and who holds each item, are for readers allowed
// equipment.read: without it the reads leave them out, refuse them by kind,
// and an item is not found. SIM cards are the same for sim_cards.read.
func TestEquipmentNeedsSight(t *testing.T) {
	f := newFixture(t)
	sim := f.sim(t, "SIM-000001", StatusActive, true)
	if _, err := f.give(t, sim.ID, f.emp, "2026-10-09"); err != nil {
		t.Fatal(err)
	}
	desk, err := f.svc.Create(f.ctx, CreateParams{Kind: KindEquipment, Params: Params{InventoryNo: "FUR-000001", Name: sp("Desk"), Category: ptr(CategoryFurniture)}}, testActor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Give(f.ctx, desk.ID, GiveParams{FormParams: FormParams{EmployeeID: f.emp.ID, GivenDate: "2026-10-09"}}, testActor); err != nil {
		t.Fatal(err)
	}
	sims := reader(ActionSIMRead)

	if _, err := f.svc.List(f.ctx, ListParams{Kind: "EQUIPMENT"}, sims); !errors.Is(err, ErrNotPermitted) {
		t.Errorf("list equipment: %v, want ErrNotPermitted", err)
	}
	if res, err := f.svc.List(f.ctx, ListParams{Kind: "SIM"}, sims); err != nil || res.Total != 1 {
		t.Errorf("list SIMs = %d, %v", res.Total, err)
	}
	if _, err := f.svc.Summary(f.ctx, "EQUIPMENT", sims); !errors.Is(err, ErrNotPermitted) {
		t.Errorf("summary equipment: %v, want ErrNotPermitted", err)
	}
	if vs, _ := f.svc.ByNumber(f.ctx, "0001", sims); len(vs) != 1 || vs[0].Kind != KindSIM {
		t.Errorf("search = %+v, want the SIM alone", vs)
	}
	if hs, _ := f.svc.ByEmployee(f.ctx, f.emp.ID, sims); len(hs) != 1 || hs[0].Asset.Kind != KindSIM {
		t.Errorf("held = %+v, want the SIM alone", hs)
	}
	if err := f.svc.Seen(f.ctx, desk.ID, sims); !errors.Is(err, ErrNotFound) {
		t.Errorf("seen desk: %v, want ErrNotFound", err)
	}
	if err := f.svc.Seen(f.ctx, sim.ID, sims); err != nil {
		t.Errorf("seen SIM: %v", err)
	}

	if vs, _ := f.svc.ByNumber(f.ctx, "0001", all); len(vs) != 2 {
		t.Errorf("search with equipment = %d, want 2", len(vs))
	}
	if hs, _ := f.svc.ByEmployee(f.ctx, f.emp.ID, all); len(hs) != 2 {
		t.Errorf("held with equipment = %d, want 2", len(hs))
	}
	if err := f.svc.Seen(f.ctx, desk.ID, all); err != nil {
		t.Errorf("seen desk with equipment: %v", err)
	}

	// Without asset.sim.read the SIM is hidden the same way.
	equipment := reader(ActionEquipmentRead)
	if _, err := f.svc.List(f.ctx, ListParams{Kind: "SIM"}, equipment); !errors.Is(err, ErrSIMsNotPermitted) {
		t.Errorf("list SIMs without sight: %v, want ErrSIMsNotPermitted", err)
	}
	if hs, _ := f.svc.ByEmployee(f.ctx, f.emp.ID, equipment); len(hs) != 1 || hs[0].Asset.Kind != KindEquipment {
		t.Errorf("held without SIMs = %+v, want the desk alone", hs)
	}
	if err := f.svc.Seen(f.ctx, sim.ID, equipment); !errors.Is(err, ErrNotFound) {
		t.Errorf("seen SIM without sight: %v, want ErrNotFound", err)
	}

	// Changeable: not found when not seen, refused when seen but not allowed.
	if err := f.svc.Changeable(f.ctx, sim.ID, reader(ActionSIMRead, ActionEquipmentRead, ActionEquipmentWrite)); !errors.Is(err, ErrMayNotChange) {
		t.Errorf("change SIM with asset.equipment.write only: %v, want ErrMayNotChange", err)
	}
	if err := f.svc.Changeable(f.ctx, sim.ID, reader(ActionSIMRead, ActionEquipmentRead, ActionSIMWrite)); err != nil {
		t.Errorf("change SIM with asset.sim.write: %v", err)
	}
	if err := f.svc.Changeable(f.ctx, desk.ID, reader(ActionSIMRead, ActionSIMWrite, ActionEquipmentWrite)); !errors.Is(err, ErrNotFound) {
		t.Errorf("change unseen desk: %v, want ErrNotFound", err)
	}
	if err := f.svc.Changeable(f.ctx, desk.ID, reader(ActionSIMRead, ActionEquipmentRead, ActionSIMWrite)); !errors.Is(err, ErrMayNotChange) {
		t.Errorf("change desk with asset.sim.write only: %v, want ErrMayNotChange", err)
	}
	// Deleting an employee still sees everything they hold.
	if held, _ := f.svc.HeldBy(f.ctx, f.emp.ID); len(held) != 2 {
		t.Errorf("HeldBy = %v, want both", held)
	}
}
