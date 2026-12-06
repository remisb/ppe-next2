package main

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/asset"
	"github.com/remisb/ppe-next2/internal/domain/catalogue"
	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/role"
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
	// The employee groups: readable exactly with their read permissions.
	ctx := context.Background()
	for _, c := range []struct {
		held          []kit.Action
		profile, size bool
	}{
		{nil, false, false},
		{[]kit.Action{kit.Action(role.EmployeeProfilesRead)}, true, false},
		{[]kit.Action{kit.Action(role.EmployeeSizesRead)}, false, true},
		{[]kit.Action{kit.Action(role.EmployeeProfilesManage), kit.Action(role.EmployeeSizesManage)}, false, false},
	} {
		m, err := authorizer.Mask(ctx, kit.Principal{Kind: kit.PrincipalUser, Actions: c.held}, employee.ResourceType)
		if err != nil || m.Readable(employee.FieldProfile) != c.profile || m.Readable(employee.FieldSizes) != c.size {
			t.Errorf("%v: profile %v, sizes %v, %v", c.held, m.Readable(employee.FieldProfile), m.Readable(employee.FieldSizes), err)
		}
	}
}

// A request's principal is always its sign-in's user (by access token or
// session cookie, authn), with that sign-in's permissions: never the system
// principal, which may do everything.
func TestPrincipalOfARequestIsItsUser(t *testing.T) {
	if p := principalOf(httptest.NewRequest("GET", "/", nil)); p.Kind != kit.PrincipalUser || len(p.Actions) != 0 {
		t.Errorf("no sign-in: %+v", p)
	}
	sub, sid := uuid.New(), uuid.New()
	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(withAuthn(r.Context(), authnResult{a: authn{UserID: sub, SessionID: sid, Perms: role.Known([]string{"asset.sim.read"}), ByCookie: true}}))
	p := principalOf(r)
	if p.Kind != kit.PrincipalUser || p.UserID != sub || p.SessionID != sid || !slices.Equal(p.Actions, []kit.Action{kit.Action(role.SIMCardsRead)}) {
		t.Errorf("principal = %+v", p)
	}
	if authorizer.Anywhere(context.Background(), p, kit.Action(role.EquipmentRead)) {
		t.Error("a request's user holds what its token does not carry")
	}
}
