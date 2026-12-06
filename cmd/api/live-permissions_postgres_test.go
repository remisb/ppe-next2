package main

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

// A request's permissions are its user's grants now (A12-2b): a role taken
// from a user refuses their very next request, by access token and by
// session cookie alike, though the token's claim still names it; given back,
// it is allowed again. access sees the change through the version every
// change bumps.
func TestPostgresPermissionsAreLive(t *testing.T) {
	api, _ := newPostgresAPI(t)
	manager, bearer := api.userWith(t, role.KeyManager)
	cookie := api.cookieSession(t, manager)
	adminTok := api.signIn(t, api.admin)
	allowed := func(want bool, when string) {
		t.Helper()
		for name, c := range map[string]call{"token": {bearer: bearer}, "cookie": {cookie: cookie}} {
			rec := api.sendAs(t, "GET", "/api/v1/users", c, nil) // identity.user.read: Manager's
			if got := rec.Code == http.StatusOK; got != want {
				t.Errorf("%s, by %s: GET /users = %d, want allowed %v", when, name, rec.Code, want)
			}
		}
	}
	allowed(true, "a manager")
	set := func(roles ...uuid.UUID) {
		t.Helper()
		rec := api.do(t, "PUT", "/api/v1/users/"+manager.ID.String(), adminTok,
			map[string]any{"email": manager.Email, "name": manager.Name, "role_ids": roles, "is_active": true})
		if rec.Code != http.StatusOK {
			t.Fatalf("set roles = %d %s", rec.Code, rec.Body)
		}
	}
	set(role.EmployeeID)
	allowed(false, "Manager taken")
	set(role.ManagerID)
	allowed(true, "Manager given back")
}
