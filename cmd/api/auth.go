package main

import (
	"net/http"

	"github.com/google/uuid"
)

// actorID returns the signed-in user's ID: the request's sign-in, by its
// session cookie, resolved by requestContext (authn.go).
func actorID(r *http.Request) (uuid.UUID, error) {
	a, ok := authnFrom(r.Context())
	if !ok || a.UserID == uuid.Nil {
		return uuid.Nil, errUnauthenticated
	}
	return a.UserID, nil
}
