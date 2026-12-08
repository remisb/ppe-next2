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

// A request's sign-in (A11-3, foundation step P6) comes one of two ways:
//   - the session cookie, a sign-in's opaque session token, as the apps send
//     it since A11-3b, which the foundation's identity module resolves since
//     A12-4b;
//   - an Authorization: Bearer access token, for clients that are not
//     browsers (the Go tests, a future mobile app). Only login and reauth
//     issue one, both on the password; since A11-3c no cookie mints one.
//
// Either way its permissions are the user's grants now, as the foundation's
// access holds them (A12-2b): access caches each user's by a version every
// change bumps, so a role given or taken reaches the next request, a token's
// too. The token's perms claim is information only.
//
// An Authorization header, when there is one, alone decides: a request
// carrying both is the access token's, and needs no CSRF header: a page on
// another site has no token to put in it, since a browser holds none and no
// cookie mints one.

// authn is who a request acts for, resolved once by requestContext.
type authn struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	// AuthTime is when the password was last entered in the sign-in.
	AuthTime time.Time
	Perms    []role.Permission
	// ByCookie: the session cookie signed the request in, so an unsafe
	// method needs the CSRF header.
	ByCookie bool
}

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

// errNoSignIn: neither an access token nor the session cookie.
var errNoSignIn = errors.New("missing or malformed authorization header")

// csrfHeader is the header a request signed in by the session cookie must
// send with an unsafe method: the foundation's (httpx.CSRFHeader). Another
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

// requestAccess is what a request asks of the foundation's access: its
// user's permissions, and every access question after (the Authorizer).
type requestAccess interface {
	kit.Authorizer
	Held(ctx context.Context, p kit.Principal) ([]kit.Action, error)
}

// resolver resolves a request's sign-in.
type resolver struct {
	live     *liveTokens
	sessions sessionTokens
	access   requestAccess
	cookies  sessionCookie
	// timeout bounds the lookups (API_REQUEST_TIMEOUT): resolve runs in
	// requestContext, before the Timeout middleware, so a stuck database
	// would otherwise hold the request past it.
	timeout time.Duration
}

// resolve is the request's sign-in, by its access token when it sends an
// Authorization header, else by its session cookie.
func (rs *resolver) resolve(r *http.Request) (authn, error) {
	if rs.timeout > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), rs.timeout)
		defer cancel()
		r = r.WithContext(ctx)
	}
	if h := r.Header.Get("Authorization"); h != "" {
		raw, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || strings.TrimSpace(raw) == "" {
			return authn{}, errNoSignIn
		}
		c, err := rs.live.check(r.Context(), strings.TrimSpace(raw))
		if err != nil {
			return authn{}, err
		}
		id, _ := uuid.Parse(c.Subject) // parse has checked it
		return rs.held(r.Context(), authn{UserID: id, SessionID: c.sessionID(), AuthTime: c.signedInAt()})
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
	return rs.held(r.Context(), authn{UserID: p.UserID, SessionID: p.SessionID, AuthTime: p.AuthTime, ByCookie: true})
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
