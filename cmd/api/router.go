package main

import (
	"errors"
	"net/http"
	"slices"

	"github.com/remisb/foundation/kit"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/platform/errtext"
)

// access is a route's authorization rule. perm empty with public false means
// any authenticated user, unless anyOf names the permissions one of which it
// needs.
type access struct {
	public bool
	perm   role.Permission
	anyOf  []role.Permission
}

type routeInfo struct {
	pattern string
	access  access
}

// router wraps ServeMux so every route is registered with an explicit access
// rule, and records the rules so tests can pin the whole policy.
type router struct {
	mux    *http.ServeMux
	routes []routeInfo
}

func newRouter() *router {
	return &router{mux: http.NewServeMux()}
}

// authed admits a request signed in (requestContext resolved it, by access
// token or session cookie) holding one of perms, any when there are none:
// 401 without a sign-in, 403 "forbidden: insufficient role" without the
// permission, as muxstack's Authenticator and Authorizer answered. A request
// signed in by the session cookie needs the CSRF header for an unsafe method.
func authed(h http.Handler, perms ...role.Permission) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := authnFrom(r.Context())
		if !ok {
			switch err := authnErr(r.Context()); {
			case errors.Is(err, errNoSignIn):
				http.Error(w, errtext.Of(err), http.StatusUnauthorized)
			case errors.Is(err, errUnauthenticated), errors.Is(err, errInvalidToken):
				http.Error(w, "unauthorized: "+errtext.Of(err), http.StatusUnauthorized)
			default:
				writeError(w, r, err)
			}
			return
		}
		if a.ByCookie && !safeMethod(r.Method) && r.Header.Get(csrfHeader) == "" {
			writeError(w, r, errCSRF)
			return
		}
		if len(perms) > 0 && !slices.ContainsFunc(perms, func(p role.Permission) bool { return slices.Contains(a.Perms, p) }) {
			http.Error(w, "forbidden: insufficient role", http.StatusForbidden)
			return
		}
		// The services that ask access themselves (the role service's
		// writes) act as the request's own principal.
		h.ServeHTTP(w, r.WithContext(kit.WithPrincipal(r.Context(), principalOf(r))))
	})
}

// named notes the route's pattern for observe before anything else runs, so
// a request that times out or panics is counted under its route.
func named(pattern string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stateFrom(r.Context()).set(func(st *requestState) { st.route = pattern })
		h.ServeHTTP(w, r)
	})
}

// public registers a route with no authentication.
func (rt *router) public(pattern string, h http.Handler) {
	rt.mux.Handle(pattern, named(pattern, h))
	rt.routes = append(rt.routes, routeInfo{pattern, access{public: true}})
}

// authenticated registers a route open to any signed-in user.
func (rt *router) authenticated(pattern string, h http.HandlerFunc) {
	rt.mux.Handle(pattern, named(pattern, authed(h)))
	rt.routes = append(rt.routes, routeInfo{pattern, access{}})
}

// restricted registers a route open to users whose token grants perm.
func (rt *router) restricted(pattern string, h http.HandlerFunc, perm role.Permission) {
	rt.mux.Handle(pattern, named(pattern, authed(h, perm)))
	rt.routes = append(rt.routes, routeInfo{pattern, access{perm: perm}})
}

// restrictedAny registers a route open to users whose token grants any of
// perms: a route that acts on more than one kind of thing, whose handler then
// checks the permission of the thing it acts on.
func (rt *router) restrictedAny(pattern string, h http.HandlerFunc, perms ...role.Permission) {
	rt.mux.Handle(pattern, named(pattern, authed(h, perms...)))
	rt.routes = append(rt.routes, routeInfo{pattern, access{anyOf: perms}})
}
