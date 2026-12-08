package main

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

// A request's permissions are its user's grants now (A12-2b): a role taken
// from a user refuses their very next request in the same sign-in; given
// back, it is allowed again. access sees the change through the version every
// change bumps.
func TestPostgresPermissionsAreLive(t *testing.T) {
	api, _ := newPostgresAPI(t)
	manager, cookie := api.userWith(t, role.KeyManager)
	adminTok := api.signIn(t, api.admin)
	allowed := func(want bool, when string) {
		t.Helper()
		rec := api.sendAs(t, "GET", "/api/v1/users", call{cookie: cookie}, nil) // identity.user.read: Manager's
		if got := rec.Code == http.StatusOK; got != want {
			t.Errorf("%s: GET /users = %d, want allowed %v", when, rec.Code, want)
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
