package main

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	accessmod "github.com/remisb/foundation/access"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/catalogue"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/role/roletest"
)

// TestDomainActionsAreTheCatalogues keeps the actions the domains ask the
// Authorizer about (they may not import role) the catalogue's keys, and the
// employee field groups the ones the Authorizer masks: a typo would deny
// silently.
func TestDomainActionsAreTheCatalogues(t *testing.T) {
	for domain, p := range map[kit.Action]role.Permission{
		asset.ActionSIMRead:         role.SIMCardsRead,
		asset.ActionSIMWrite:        role.SIMCardsManage,
		asset.ActionEquipmentRead:   role.EquipmentRead,
		asset.ActionEquipmentWrite:  role.AssetsManage,
		employee.ActionProfileWrite: role.EmployeeProfilesManage,
		employee.ActionSizesWrite:   role.EmployeeSizesManage,
		catalogue.ActionPricesWrite: role.ItemPricesManage,
	} {
		if string(domain) != string(p) {
			t.Errorf("a domain asks %s, the catalogue's is %s", domain, p)
		}
	}
	// The employee groups: readable exactly with their read permissions, as
	// access masks them with the API's configuration (authorization).
	ctx := context.Background()
	acc, mem, err := roletest.NewMemAccess(everyoneActive{}, authorization())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		held          []kit.Action
		profile, size bool
	}{
		{nil, false, false},
		{[]kit.Action{kit.Action(role.EmployeeProfilesRead)}, true, false},
		{[]kit.Action{kit.Action(role.EmployeeSizesRead)}, false, true},
		{[]kit.Action{kit.Action(role.EmployeeProfilesManage), kit.Action(role.EmployeeSizesManage)}, false, false},
	} {
		who, held := uuid.New(), uuid.New()
		mem.PutRole(accessmod.Role{ID: held, Name: "Held " + held.String()[:8], Actions: c.held})
		mem.Give(who, held)
		m, err := acc.Mask(ctx, kit.Principal{Kind: kit.PrincipalUser, ID: who, UserID: who, Caps: kit.CapsFull}, employee.ResourceType)
		if err != nil || m.Readable(employee.FieldProfile) != c.profile || m.Readable(employee.FieldSizes) != c.size {
			t.Errorf("%v: profile %v, sizes %v, %v", c.held, m.Readable(employee.FieldProfile), m.Readable(employee.FieldSizes), err)
		}
	}
}

// A request's principal is always its sign-in's user (by access token or
// session cookie, authn), whose grants in access decide (no action ceiling):
// never the system principal, which may do everything.
func TestPrincipalOfARequestIsItsUser(t *testing.T) {
	if p := principalOf(httptest.NewRequest("GET", "/", nil)); p.Kind != kit.PrincipalUser || p.UserID != uuid.Nil || p.Actions != nil {
		t.Errorf("no sign-in: %+v", p)
	}
	sub, sid := uuid.New(), uuid.New()
	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(withAuthn(r.Context(), authnResult{a: authn{UserID: sub, SessionID: sid, Perms: role.Known([]string{"asset.sim.read"}), ByCookie: true}}))
	p := principalOf(r)
	if p.Kind != kit.PrincipalUser || p.UserID != sub || p.ID != sub || p.SessionID != sid || p.Actions != nil {
		t.Errorf("principal = %+v", p)
	}
	acc, _, err := roletest.NewMemAccess(everyoneActive{}, authorization())
	if err != nil {
		t.Fatal(err)
	}
	if acc.Anywhere(context.Background(), p, kit.Action(role.SIMCardsRead)) {
		t.Error("a request's user holds what their sign-in names, though access grants them nothing")
	}
}

// everyoneActive is access's Principals for tests with no users table.
type everyoneActive struct{}

func (everyoneActive) Active(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}
