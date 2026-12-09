package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// A request's sign-in (A11-3, foundation step P6) is its session cookie, a
// sign-in's opaque session token, which the foundation's identity module
// resolves (A12-4b). Since A12-4c there is no other way: the JWT access token
// a Bearer header carried is gone, and an Authorization header is ignored.
// Identity's API tokens, for clients that are not browsers, will be a step of
// their own.
//
// Its permissions are the user's grants now, as the foundation's access holds
// them (A12-2b): access caches each user's by a version every change bumps,
// so a role given or taken reaches the next request. An unsafe method needs
// the CSRF header (router.go's authed).
//
// A published app on its own origin (API_APPS_URL, A15-2) signs in by an app
// token instead, as Authorization: Bearer: identity's, handed over by its
// user's session (apps-routes.go) and capped to the app's actions. A request
// from that origin is never signed in by the cookie (the apps origin is the
// same site, so SameSite would not stop the browser sending it), and an
// Authorization header from anywhere else is still ignored. An app token's
// request needs no CSRF header (no cookie signs it in), reaches only the
// routes its permissions allow or that admit apps (router.go), and never
// passes a recent sign-in's check.

// authn is who a request acts for, resolved once by requestContext.
type authn struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	// AuthTime is when the password was last entered in the sign-in.
	AuthTime time.Time
	Perms    []role.Permission
	// app is the app token's principal (kit.PrincipalAppToken, its app and
	// actions) when one signed the request in; zero for the session cookie.
	app kit.Principal
}

// byApp reports whether an app token signed the request in.
func (a authn) byApp() bool { return a.app.Kind == kit.PrincipalAppToken }

type authnKey struct{}

// authnResult is a request's resolved sign-in, or why there is none.
type authnResult struct {
	a   authn
	err error
}

func withAuthn(ctx context.Context, res authnResult) context.Context {
	return context.WithValue(ctx, authnKey{}, res)
}

// authnFrom is the request's sign-in; false when it has none.
func authnFrom(ctx context.Context) (authn, bool) {
	res, ok := ctx.Value(authnKey{}).(authnResult)
	return res.a, ok && res.err == nil
}

// authnErr is why the request has no sign-in: errNoSignIn when it carries
// none, errUnauthenticated or a database error otherwise.
func authnErr(ctx context.Context) error {
	res, ok := ctx.Value(authnKey{}).(authnResult)
	if !ok {
		return errNoSignIn
	}
	return res.err
}

// errNoSignIn: no session cookie.
var errNoSignIn = errors.New("not signed in")

// csrfHeader is the header a signed-in request must send with an unsafe
// method: the foundation's (httpx.CSRFHeader). Another
// site's form or image cannot set it, and a cross-origin script that could
// is refused by CORS before it sends.
const csrfHeader = "X-Requested-With"

var errCSRF = apperr.New(apperr.Forbidden, "auth.csrf_header_missing", "the "+csrfHeader+" header is required")

// safeMethod is a method that changes nothing, which needs no CSRF header.
func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sessionTokens is what the resolver needs of identity: the sign-in a
// session token holds (*identity.Service), its use recorded.
type sessionTokens interface {
	Resolve(ctx context.Context, token string) (kit.Principal, error)
}

// appTokens is what the resolver needs of identity for published apps: the
// sign-in an app token holds (*identity.Service).
type appTokens interface {
	ResolveAppToken(ctx context.Context, raw string) (kit.Principal, error)
}

// requestAccess is what a request asks of the foundation's access: its
// user's permissions, and every access question after (the Authorizer).
type requestAccess interface {
	kit.Authorizer
	Held(ctx context.Context, p kit.Principal) ([]kit.Action, error)
}

// resolver resolves a request's sign-in.
type resolver struct {
	sessions sessionTokens
	access   requestAccess
	cookies  sessionCookie
	// apps resolves app tokens sent from appsOrigin (API_APPS_URL); with
	// either unset no request is signed in by one.
	apps       appTokens
	appsOrigin string
	// timeout bounds the lookups (API_REQUEST_TIMEOUT): resolve runs in
	// requestContext, before the Timeout middleware, so a stuck database
	// would otherwise hold the request past it.
	timeout time.Duration
}

// fromApps reports whether r comes from the published apps' origin.
func (rs *resolver) fromApps(r *http.Request) bool {
	return rs.appsOrigin != "" && r.Header.Get("Origin") == rs.appsOrigin
}

// resolve is the request's sign-in: from the apps origin by its app token
// alone, else by its session cookie, an Authorization header not read
// (A12-4c).
func (rs *resolver) resolve(r *http.Request) (authn, error) {
	if rs.timeout > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), rs.timeout)
		defer cancel()
		r = r.WithContext(ctx)
	}
	if rs.fromApps(r) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		raw = strings.TrimSpace(raw)
		if !ok || raw == "" || rs.apps == nil {
			return authn{}, errNoSignIn
		}
		p, err := rs.apps.ResolveAppToken(r.Context(), raw)
		if errors.Is(err, identity.ErrSessionNotFound) {
			return authn{}, errUnauthenticated
		}
		if err != nil {
			return authn{}, err
		}
		return rs.held(r.Context(), authn{UserID: p.UserID, SessionID: p.SessionID, app: p})
	}
	raw := rs.cookies.value(r)
	if raw == "" || rs.sessions == nil {
		return authn{}, errNoSignIn
	}
	p, err := rs.sessions.Resolve(r.Context(), raw)
	if errors.Is(err, identity.ErrSessionNotFound) || errors.Is(err, identity.ErrMFAPending) {
		return authn{}, errUnauthenticated
	}
	if err != nil {
		return authn{}, err
	}
	return rs.held(r.Context(), authn{UserID: p.UserID, SessionID: p.SessionID, AuthTime: p.AuthTime})
}

// held is a with its user's permissions now: their grants in access, those
// the catalogue knows, in its order. access reads the user's version on each
// call (here, and again in each domain Check, Filter or Mask): a query or a
// few per signed-in request, accepted at PPE's size; one Held per request
// passed down would save them, should it matter.
func (rs *resolver) held(ctx context.Context, a authn) (authn, error) {
	actions, err := rs.access.Held(ctx, a.principal())
	if err != nil {
		return authn{}, err
	}
	keys := make([]string, len(actions))
	for i, act := range actions {
		keys[i] = string(act)
	}
	a.Perms = role.Known(keys)
	return a, nil
}

// sessionCookie is the session token's cookie: __Host-ppe_session over https
// (Secure, Path=/, no Domain, as the prefix demands), ppe_session over http
// (development and e2e). It is set, read and cleared by this one rule.
type sessionCookie struct {
	secure bool
}

func (c sessionCookie) name() string {
	if c.secure {
		return "__Host-ppe_session"
	}
	return "ppe_session"
}

func (c sessionCookie) value(r *http.Request) string {
	ck, err := r.Cookie(c.name())
	if err != nil {
		return ""
	}
	return ck.Value
}

// set gives the browser raw for sign-in s: kept until it expires with Keep me
// signed in, else until the browser closes.
func (c sessionCookie) set(w http.ResponseWriter, raw string, s identity.Session, now time.Time) {
	ck := &http.Cookie{
		Name: c.name(), Value: raw, Path: "/",
		HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteStrictMode,
	}
	if s.KeepSignedIn {
		ck.Expires = s.ExpiresAt
		ck.MaxAge = max(1, int(s.ExpiresAt.Sub(now).Seconds()))
	}
	http.SetCookie(w, ck)
}

func (c sessionCookie) clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: c.name(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteStrictMode,
	})
}
