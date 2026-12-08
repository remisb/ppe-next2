package main

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/remisb/foundation/kit"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

// holds reports whether the request's sign-in grants p, as the Authorizer
// answers it. Routes need one permission each (router); this is for what a
// route shows depending on more.
func holds(r *http.Request, p role.Permission) bool {
	return authorizerFrom(r.Context()).Anywhere(r.Context(), principalOf(r), kit.Action(p))
}

// actorID returns the signed-in user's ID: the request's sign-in, by its
// session cookie, resolved by requestContext (authn.go).
func actorID(r *http.Request) (uuid.UUID, error) {
	a, ok := authnFrom(r.Context())
	if !ok || a.UserID == uuid.Nil {
		return uuid.Nil, errUnauthenticated
	}
	return a.UserID, nil
}
