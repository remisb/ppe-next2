package main

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/muxstack/middleware"

	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/platform/authz"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
)

// authorizer answers every access question the domains ask (A11-2, the
// foundation's P5): from the token's permissions, every grant on the tenant
// root, until the foundation's access answers from server sessions (A11-3).
var authorizer = authz.New(authz.Config{
	Fields: map[string]map[string]kit.Action{
		employee.ResourceType: {
			employee.FieldProfile: kit.Action(role.EmployeeProfilesRead),
			employee.FieldSizes:   kit.Action(role.EmployeeSizesRead),
		},
	},
	// The Document Vault's labels, each with the action it requires (A11-2b).
	Labels: vaultdoc.LabelActions(),
})

// principalOf is who the request acts for: the token's user, with the
// permissions the token carries (read through role.Known by the verifier).
// It is always a user: the system principal, which may do everything, is
// for jobs and the demo seed, never a request.
func principalOf(r *http.Request) kit.Principal {
	p := kit.Principal{Kind: kit.PrincipalUser, Tenant: kit.DefaultTenant, Caps: kit.CapsFull, Actions: []kit.Action{}}
	c, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		return p
	}
	if id, err := uuid.Parse(c.Subject); err == nil {
		p.ID, p.UserID = id, id
	}
	for _, k := range c.Roles {
		p.Actions = append(p.Actions, kit.Action(k))
	}
	return p
}

// systemPrincipal is the system acting: the demo seed.
var systemPrincipal = kit.Principal{Kind: kit.PrincipalSystem, Tenant: kit.DefaultTenant, Caps: kit.CapsFull}
