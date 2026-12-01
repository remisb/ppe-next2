package authz

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
)

var ctx = context.Background()

func user(actions ...kit.Action) kit.Principal {
	id := uuid.New()
	return kit.Principal{Kind: kit.PrincipalUser, ID: id, UserID: id, Tenant: kit.DefaultTenant, Caps: kit.CapsFull, Actions: actions}
}

func newTest() *Authorizer {
	return New(Config{Fields: map[string]map[string]kit.Action{
		"employee": {"profile": "employee.profile.read", "size": "employee.size.read"},
	}})
}

// Check: allowed when held; Forbidden when the resource's read is held
// (seen but not allowed); NotFound when not even that.
func TestCheckDeniesAsAccessDoes(t *testing.T) {
	z := newTest()
	sim := kit.Resource{Type: "asset.sim"}
	for _, c := range []struct {
		name string
		p    kit.Principal
		a    kit.Action
		ok   bool
		want apperr.Kind
	}{
		{"held", user("asset.sim.write"), "asset.sim.write", true, 0},
		{"seen, not allowed", user("asset.sim.read"), "asset.sim.write", false, apperr.Forbidden},
		{"not seen", user("asset.equipment.write"), "asset.sim.write", false, apperr.NotFound},
		{"nothing", user(), "asset.sim.read", false, apperr.NotFound},
		{"write held, read not: write allowed", user("asset.sim.write"), "asset.sim.write", true, 0},
		{"write held, read not: read denied", user("asset.sim.write"), "asset.sim.read", false, apperr.NotFound},
	} {
		err := z.Check(ctx, c.p, c.a, sim)
		if c.ok {
			if err != nil || !z.Can(ctx, c.p, c.a, sim) {
				t.Errorf("%s: %v, want allowed", c.name, err)
			}
			continue
		}
		if apperr.KindOf(err) != c.want || z.Can(ctx, c.p, c.a, sim) {
			t.Errorf("%s: %v, want %s", c.name, err, c.want)
		}
	}
}

func TestAnywhereAndFilter(t *testing.T) {
	z := newTest()
	p := user("asset.sim.read")
	if !z.Anywhere(ctx, p, "asset.sim.read") || z.Anywhere(ctx, p, "asset.equipment.read") {
		t.Error("Anywhere")
	}
	if w, err := z.Filter(ctx, p, "asset.sim.read", "asset.sim"); err != nil || !w.All() || w.Self() || w.IDs("tenant") != nil {
		t.Errorf("Filter held = %v, %v", w, err)
	}
	if w, err := z.Filter(ctx, p, "asset.equipment.read", "asset.equipment"); err != nil || w.All() {
		t.Errorf("Filter not held = %v, %v", w, err)
	}
}

func TestMask(t *testing.T) {
	z := newTest()
	m, err := z.Mask(ctx, user("employee.size.read"), "employee")
	if err != nil || m.Readable("profile") || !m.Readable("size") || !slices.Equal(m.Redacted(), []string{"profile"}) {
		t.Errorf("mask = %v, %v", m, err)
	}
	if m.Readable("unknown") {
		t.Error("a group the configuration does not name is readable")
	}
	if m, _ := z.Mask(ctx, user("employee.size.read"), "nothing"); m.Readable("size") || len(m.Redacted()) != 0 {
		t.Error("a type with no groups reads one")
	}
}

// The system principal (jobs, the demo seed) may do everything; a user
// principal holding nothing, nothing.
func TestSystemMayDoEverything(t *testing.T) {
	z := newTest()
	sys := kit.Principal{Kind: kit.PrincipalSystem}
	if !z.Can(ctx, sys, "asset.equipment.write", kit.Resource{Type: "asset.equipment"}) || !z.Anywhere(ctx, sys, "catalogue.item_price.write") {
		t.Error("system denied")
	}
	if m, _ := z.Mask(ctx, sys, "employee"); !m.Readable("profile") || !m.Readable("size") {
		t.Error("system masked")
	}
	if z.Anywhere(ctx, kit.Principal{Kind: kit.PrincipalUser}, "asset.sim.read") {
		t.Error("an empty user principal holds something")
	}
}

// A resource's labels each require their action: all held, allowed; one
// missing or a label not mapped, NotFound; the system principal passes.
func TestLabels(t *testing.T) {
	z := New(Config{Labels: map[string]kit.Action{"vault": "vault.document.read", "asset.sim": "asset.sim.read"}})
	doc := func(labels ...string) kit.Resource { return kit.Resource{Type: "vault.document", Labels: labels} }
	reader := user("vault.document.read", "asset.sim.read")
	if !z.Can(ctx, reader, "vault.document.read", doc("vault", "asset.sim")) {
		t.Error("every label held: denied")
	}
	if err := z.Check(ctx, user("vault.document.read"), "vault.document.read", doc("vault", "asset.sim")); apperr.KindOf(err) != apperr.NotFound {
		t.Errorf("a label's action missing = %v, want NotFound", err)
	}
	if err := z.Check(ctx, reader, "vault.document.read", doc("vault", "unknown")); apperr.KindOf(err) != apperr.NotFound {
		t.Errorf("a label not mapped = %v, want NotFound", err)
	}
	if !z.Can(ctx, kit.Principal{Kind: kit.PrincipalSystem}, "vault.document.read", doc("vault", "unknown")) {
		t.Error("the system principal denied")
	}
	if z.Can(ctx, user("asset.sim.read"), "vault.document.read", doc("asset.sim")) {
		t.Error("the action itself is still required")
	}
}
