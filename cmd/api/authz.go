package main

import (
	"context"
	"net/http"
	"slices"

	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/employee"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/platform/authz"
	vaultdoc "github.com/remisb/ppe-next2/internal/vault/document"
)

// authorization is what the foundation's access, the API's Authorizer since
// A12-2b, knows of PPE's resources: the employee's field groups, each with
// the action that reads it, and the Document Vault's labels (A11-2b), each
// with the action it requires.
func authorization() role.AccessOption {
	return role.WithAuthorization(map[string]map[string]kit.Action{
		employee.ResourceType: {
			employee.FieldProfile: kit.Action(role.EmployeeProfilesRead),
			employee.FieldSizes:   kit.Action(role.EmployeeSizesRead),
			// A person's qualifications (ADR 0011): their events on the person's Changes.
			employee.FieldQualifications: kit.Action(role.QualificationsRead),
		},
	}, vaultdoc.LabelActions())
}

type authorizerKey struct{}

// withAuthorizer is ctx carrying the Authorizer for the request's handlers
// (requestContext).
func withAuthorizer(ctx context.Context, z kit.Authorizer) context.Context {
	return context.WithValue(ctx, authorizerKey{}, z)
}

// authorizerFrom is the request's Authorizer; with none, denyAll.
func authorizerFrom(ctx context.Context) kit.Authorizer {
	if z, ok := ctx.Value(authorizerKey{}).(kit.Authorizer); ok && z != nil {
		return z
	}
	return denyAll
}

// denyAll allows a request's user nothing: they carry no actions, and it
// knows no labels or field groups.
var denyAll = authz.New(authz.Config{})

// principalOf is who the request acts for: its user, whose grants in access
// decide what it may do (no action ceiling), with the sign-in's session and
// time (step-up); or, signed in by an app token (A15-2), the token's
// principal, its user's grants capped to the app's actions, never stepped
// up. It is never the system principal, which may do everything: that is
// for jobs and the demo seed. With no sign-in it is a user of no id, who
// holds nothing.
func principalOf(r *http.Request) kit.Principal {
	a, ok := authnFrom(r.Context())
	if !ok {
		return kit.Principal{Kind: kit.PrincipalUser, Tenant: kit.DefaultTenant, Caps: kit.CapsFull}
	}
	return a.principal()
}

// principal is a's user as access sees them; an app token's principal as
// identity resolved it.
func (a authn) principal() kit.Principal {
	if a.byApp() {
		p := a.app
		p.Actions = slices.Clone(p.Actions)
		return p
	}
	return kit.Principal{
		Kind: kit.PrincipalUser, ID: a.UserID, UserID: a.UserID, Tenant: kit.DefaultTenant,
		SessionID: a.SessionID, AuthTime: a.AuthTime, AAL: kit.AAL1, Caps: kit.CapsFull,
	}
}

// systemPrincipal is the system acting: the demo seed.
var systemPrincipal = kit.Principal{Kind: kit.PrincipalSystem, Tenant: kit.DefaultTenant, Caps: kit.CapsFull}
