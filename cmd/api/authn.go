package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/apperr"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/session"
)

// A request's sign-in (A11-3, foundation step P6) comes one of two ways:
//   - the session cookie, a sign-in's opaque session token, as the apps send
//     it since A11-3b: its permissions are the user's roles' now (permCache);
//   - an Authorization: Bearer access token, for clients that are not
//     browsers (the Go tests, a future mobile app): its permissions are the
//     token's. Only login and reauth issue one, both on the password; since
//     A11-3c no cookie mints one.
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

// sessionTokens is what the resolver needs of the session service.
type sessionTokens interface {
	ByToken(ctx context.Context, raw string) (session.Session, error)
}

// resolver resolves a request's sign-in.
type resolver struct {
	live     *liveTokens
	sessions sessionTokens
	perms    *permCache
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
		return authn{UserID: id, SessionID: c.sessionID(), AuthTime: c.signedInAt(), Perms: c.permissions()}, nil
	}
	raw := rs.cookies.value(r)
	if raw == "" || rs.sessions == nil {
		return authn{}, errNoSignIn
	}
	s, err := rs.sessions.ByToken(r.Context(), raw)
	if errors.Is(err, session.ErrNotFound) {
		return authn{}, errUnauthenticated
	}
	if err != nil {
		return authn{}, err
	}
	perms, err := rs.perms.of(r.Context(), s.UserID)
	if err != nil {
		return authn{}, err
	}
	return authn{UserID: s.UserID, SessionID: s.ID, AuthTime: s.AuthenticatedAt, Perms: perms, ByCookie: true}, nil
}

// permsLive is how long a user's permissions, read from their roles, serve a
// session cookie's requests before they are read again: a role change reaches
// a signed-in user within it (permCache.forget drops them at once in this
// process), where an access token kept the old ones until it was renewed.
const permsLive = 5 * time.Second

// rolePermissions is what permCache reads.
type rolePermissions interface {
	PermissionsOf(ctx context.Context, userID uuid.UUID) ([]role.Permission, error)
}

// permCache is the permissions of the users signed in by cookie, each read
// at most every permsLive.
type permCache struct {
	roles rolePermissions
	now   func() time.Time

	mu   sync.Mutex
	seen map[uuid.UUID]permsSeen
}

type permsSeen struct {
	perms []role.Permission
	at    time.Time
}

func newPermCache(roles rolePermissions) *permCache {
	return &permCache{roles: roles, now: time.Now, seen: map[uuid.UUID]permsSeen{}}
}

// of is userID's permissions now, from their roles.
func (c *permCache) of(ctx context.Context, userID uuid.UUID) ([]role.Permission, error) {
	c.mu.Lock()
	s, ok := c.seen[userID]
	c.mu.Unlock()
	if ok && c.now().Sub(s.at) < permsLive {
		return s.perms, nil
	}
	perms, err := c.roles.PermissionsOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.seen) >= 1024 {
		for id, x := range c.seen {
			if now.Sub(x.at) >= permsLive {
				delete(c.seen, id)
			}
		}
	}
	c.seen[userID] = permsSeen{perms: perms, at: now}
	return perms, nil
}

// forget drops every user's permissions: a role or a user's roles changed.
func (c *permCache) forget() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.seen)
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
// signed in, else until the browser closes, as the refresh cookie.
func (c sessionCookie) set(w http.ResponseWriter, raw string, s session.Session, now time.Time) {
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
