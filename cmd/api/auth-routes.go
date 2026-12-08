package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/remisb/muxstack/middleware"

	"github.com/remisb/foundation/identity"
	"github.com/remisb/foundation/kit/apperr"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/monitor"
	"github.com/remisb/ppe-next2/internal/security"
)

// errRecentSignInRequired refuses managing users when the password was last
// entered longer than API_RECENT_SIGN_IN ago (403). The web app recognises the
// message, asks for the password (POST /api/v1/auth/reauth) and tries again.
var errRecentSignInRequired = apperr.New(apperr.Forbidden, "auth.recent_sign_in_required", "recent sign-in required")

// errTooManyAttempts refuses a sign-in for an account that has had too many
// failed ones recently (429).
var errTooManyAttempts = apperr.New(apperr.TooMany, "auth.too_many_attempts", "too many failed sign-ins for this account; try again later")

// errWrongPassword is a reauth's wrong password: a 400 naming the field, not
// a 401, which would sign the app out.
var errWrongPassword = fmt.Errorf("%w: password is incorrect", user.ErrInvalid)

// errReauthNeedsCookie refuses a reauth without the session cookie (400): a
// client with an access token alone has no sign-in token for identity to
// confirm (A12-4b). Not a 401, which would tell it it is signed out.
var errReauthNeedsCookie = apperr.New(apperr.Invalid, "auth.session_cookie_required", "confirming the password needs the session cookie")

type authHandler struct {
	users    *user.Service
	roles    *role.Service
	identity *identity.Service
	metrics  *monitor.Metrics
	tokens   *tokens
	cookies  cookiePolicy
	// session is the session token's cookie (authn.go, A11-3).
	session sessionCookie
}

// registerAuthRoutes mounts sign-in and the signed-in devices.
//
// A sign-in is a session of the foundation's identity module (A12-4b),
// which checks the password, keeps the session, limits failed attempts per
// email and writes the security log. The apps carry it in the HttpOnly
// session cookie (authn.go, A11-3). The short access token that login and
// reauth also return is for clients that are not browsers (tests, a future
// mobile app), sent as a Bearer header; a browser's cookie never mints one.
// login and logout are public because the password or the cookie, not a
// token, says who is asking. The refresh exchange (POST /auth/session) of
// browsers signed in before A11-3a went with A12-4b: it answers 401 and
// clears the refresh cookie, and such a browser signs in again.
//
// Two limits slow password guessing, at login and when the password is
// confirmed again (reauth). Every attempt counts against the client address
// (middleware.ClientAddr, resolved by the global ClientIP middleware), which
// stops one address spreading guesses across many accounts. Failed attempts
// also count against the email, in identity's security log, which stops
// many addresses guessing at one account, across restarts and instances
// (docs/specs/security-service.md).
func registerAuthRoutes(rt *router, svc services, tokens *tokens, cfg config) {
	h := &authHandler{
		users: svc.users, roles: svc.roles, identity: svc.identity, metrics: svc.metrics,
		tokens: tokens, cookies: newCookiePolicy(cfg), session: sessionCookie{secure: strings.HasPrefix(cfg.PublicBaseURL, "https://")},
	}
	limiter := middleware.RateLimiter(middleware.RateLimitConfig{
		RequestsPerInterval: cfg.LoginRateLimit,
		Interval:            cfg.LoginRateInterval,
		KeyFunc:             middleware.ClientAddr,
	})
	rt.public("POST /api/v1/auth/login", middleware.Chain(http.HandlerFunc(h.login), limiter))
	rt.public("POST /api/v1/auth/logout", http.HandlerFunc(h.logout))
	rt.authenticated("POST /api/v1/auth/reauth", limiter(http.HandlerFunc(h.reauth)).ServeHTTP)
	rt.authenticated("GET /api/v1/auth/session", h.currentSession)
	rt.public("POST /api/v1/auth/session", http.HandlerFunc(h.exchange))
	rt.authenticated("GET /api/v1/auth/sessions", h.listSessions)
	rt.authenticated("DELETE /api/v1/auth/sessions", h.endOtherSessions)
	rt.authenticated("DELETE /api/v1/auth/sessions/{id}", h.endSession)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	// KeepSignedIn is "Keep me signed in": a cookie that outlives the browser
	// and the longer session limits.
	KeepSignedIn bool `json:"keep_signed_in"`
}

// loginResponse is login's and reauth's answer. The access token in it is for
// clients that are not browsers (tests, a future mobile app); the apps ignore it
// and use the session cookie set alongside.
type loginResponse struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresIn   int64     `json:"expires_in"`
	ExpiresAt   time.Time `json:"expires_at"`
	User        user.User `json:"user"`
}

func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	if !h.cookies.sameOrigin(r) {
		writeError(w, r, errCrossOrigin)
		return
	}
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	in, err := h.identity.SignIn(r.Context(), req.Email, req.Password, req.KeepSignedIn)
	if err == nil && in.Next != identity.NextDone {
		// No role of PPE's asks a second factor before A12-5; a sign-in
		// waiting for one is ended rather than left half done.
		slog.WarnContext(r.Context(), "a sign-in waits for a second factor PPE cannot take", slog.String("next", in.Next))
		err = h.identity.SignOut(r.Context(), in.Token)
		if err == nil {
			err = errUnauthenticated
		}
	}
	if err != nil {
		h.refused(w, r, err, user.ErrInvalidCredentials)
		return
	}
	u, err := h.users.Get(r.Context(), in.User.ID)
	if err != nil {
		// No cookie is set: end the sign-in rather than leave it among the
		// user's devices.
		if serr := h.identity.SignOut(r.Context(), in.Token); serr != nil {
			slog.WarnContext(r.Context(), "a sign-in left live after a failed login", slog.Any("error", serr))
		}
		writeError(w, r, err)
		return
	}
	h.cookies.clear(w) // a refresh cookie from before A11-3a counts for nothing now
	h.session.set(w, in.Token, in.Session, h.tokens.now())
	h.writeToken(w, r, u, in.Session)
}

// refused writes a refused sign-in or reauth, counting it by reason in the
// metrics: wrong is what a wrong password answers.
func (h *authHandler) refused(w http.ResponseWriter, r *http.Request, err, wrong error) {
	var refusal *identity.Refusal
	switch {
	case errors.As(err, &refusal):
		h.metrics.SignInFailed(refusal.Reason)
		err = wrong
	case errors.Is(err, identity.ErrWrongPassword):
		h.metrics.SignInFailed(security.ReasonBadPassword)
		err = wrong
	case errors.Is(err, identity.ErrTooManyAttempts):
		h.metrics.SignInFailed(security.ReasonTooManyAttempts)
		err = tooManyAttempts(w, err)
	case errors.Is(err, identity.ErrSessionNotFound), errors.Is(err, identity.ErrMFAPending):
		err = errUnauthenticated
	}
	writeError(w, r, err)
}

// tooManyAttempts answers identity's ErrTooManyAttempts (err) as
// errTooManyAttempts, with Retry-After the wait identity gives.
func tooManyAttempts(w http.ResponseWriter, err error) error {
	if e, ok := apperr.As(err); ok {
		if wait, ok := e.Meta["retry_after"].(int); ok {
			w.Header().Set("Retry-After", strconv.Itoa(wait))
		}
	}
	return errTooManyAttempts
}

// sessionResponse is the request's sign-in as GET /auth/session answers it:
// the user, what their roles allow now and the sign-in itself, all an app
// needs without an access token.
type sessionResponse struct {
	User        user.User `json:"user"`
	Permissions []string  `json:"permissions"`
	SessionID   string    `json:"session_id"`
	// AuthTime is when the password was last entered in this sign-in.
	AuthTime time.Time `json:"auth_time"`
}

// currentSession is the request's sign-in, by session cookie or access token.
func (h *authHandler) currentSession(w http.ResponseWriter, r *http.Request) {
	a, ok := authnFrom(r.Context())
	if !ok {
		writeError(w, r, errUnauthenticated)
		return
	}
	u, err := h.users.Get(r.Context(), a.UserID)
	if errors.Is(err, user.ErrNotFound) {
		err = errUnauthenticated
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, sessionResponse{User: u, Permissions: role.Strings(a.Perms), SessionID: a.SessionID.String(), AuthTime: a.AuthTime.UTC()})
}

// exchange traded a refresh cookie for a session cookie (A11-3b) until
// A12-4b: refresh tokens went with PPE's own sessions, so it clears the
// refresh cookie and answers 401, and the browser signs in again. The
// session cookie is left: an app built before A12-4b may call this while
// another tab's Confirm your password has just given it a new one.
func (h *authHandler) exchange(w http.ResponseWriter, r *http.Request) {
	if !h.cookies.sameOrigin(r) {
		writeError(w, r, errCrossOrigin)
		return
	}
	h.cookies.clear(w)
	writeError(w, r, errUnauthenticated)
}

// logout ends the cookie's session and clears the cookies. It always
// succeeds: a missing, unknown or already ended session leaves nothing to end.
func (h *authHandler) logout(w http.ResponseWriter, r *http.Request) {
	if !h.cookies.sameOrigin(r) {
		writeError(w, r, errCrossOrigin)
		return
	}
	if err := h.identity.SignOut(r.Context(), h.session.value(r)); err != nil {
		writeError(w, r, err)
		return
	}
	h.cookies.clear(w)
	h.session.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

type reauthRequest struct {
	Password string `json:"password"`
}

// reauth confirms the signed-in user's password in the session cookie's
// sign-in (identity's Reconfirm, which rotates its token) and returns a new
// access token whose auth_time is now, for actions that need a recent
// sign-in (requireRecentSignIn). It needs the session cookie: a client with
// an access token alone has no sign-in token to confirm (errReauthNeedsCookie). A wrong
// password is a 400 naming the field, not a 401, which would sign the app out.
func (h *authHandler) reauth(w http.ResponseWriter, r *http.Request) {
	a, ok := authnFrom(r.Context())
	if !ok {
		writeError(w, r, errUnauthenticated)
		return
	}
	raw := h.session.value(r)
	if raw == "" {
		writeError(w, r, errReauthNeedsCookie)
		return
	}
	var req reauthRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	// The cookie must be the request's user's sign-in before it is confirmed,
	// which rotates its token: another's would be signed out.
	p, err := h.identity.Resolve(r.Context(), raw)
	if err == nil && p.UserID != a.UserID {
		err = errUnauthenticated
	}
	var in identity.SignedIn
	if err == nil {
		in, err = h.identity.Reconfirm(r.Context(), raw, req.Password)
	}
	if err != nil {
		h.refused(w, r, err, errWrongPassword)
		return
	}
	u, err := h.users.Get(r.Context(), in.User.ID)
	if errors.Is(err, user.ErrNotFound) {
		err = errUnauthenticated
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.session.set(w, in.Token, in.Session, h.tokens.now())
	h.writeToken(w, r, u, in.Session)
}

// writeToken issues u an access token for session s, its claim what u's
// grants allow now (information only since A12-2b), and writes it.
func (h *authHandler) writeToken(w http.ResponseWriter, r *http.Request, u user.User, s identity.Session) {
	perms, err := h.roles.PermissionsOf(r.Context(), u.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	token, exp, err := h.tokens.issue(u, perms, s.ID, s.AuthenticatedAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(exp.Sub(h.tokens.now()).Seconds()),
		ExpiresAt:   exp.UTC(),
		User:        u,
	})
}

// signedInDevice is one of the user's sessions as Account lists it.
type signedInDevice struct {
	ID string `json:"id"`
	// Current is the session the request's token belongs to: this device.
	Current      bool      `json:"current"`
	KeepSignedIn bool      `json:"keep_signed_in"`
	CreatedAt    time.Time `json:"created_at"`
	LastUsedAt   time.Time `json:"last_used_at"`
	// ExpiresAt is when it ends if not used before: the earlier of its idle
	// and absolute limits.
	ExpiresAt time.Time `json:"expires_at"`
	UserAgent string    `json:"user_agent"`
	IP        string    `json:"ip"`
}

func (h *authHandler) listSessions(w http.ResponseWriter, r *http.Request) {
	a, ok := h.signedIn(w, r)
	if !ok {
		return
	}
	list, err := h.identity.Sessions(r.Context(), a.principal())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]signedInDevice, 0, len(list))
	for _, s := range list {
		ends := s.ExpiresAt
		if s.IdleExpiresAt.Before(ends) {
			ends = s.IdleExpiresAt
		}
		out = append(out, signedInDevice{
			ID: s.ID.String(), Current: s.ID == a.SessionID, KeepSignedIn: s.KeepSignedIn,
			CreatedAt: s.CreatedAt.UTC(), LastUsedAt: s.LastUsedAt.UTC(), ExpiresAt: ends.UTC(), UserAgent: s.UserAgent, IP: s.IP,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// endOtherSessions signs the user out everywhere but this device.
func (h *authHandler) endOtherSessions(w http.ResponseWriter, r *http.Request) {
	a, ok := h.signedIn(w, r)
	if !ok {
		return
	}
	if err := h.identity.EndSession(r.Context(), a.principal(), uuid.Nil, true); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// endSession signs one of the user's devices out; another user's is a 404.
func (h *authHandler) endSession(w http.ResponseWriter, r *http.Request) {
	a, ok := h.signedIn(w, r)
	if !ok {
		return
	}
	id, err := parseUUIDPath(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.identity.EndSession(r.Context(), a.principal(), id, false); err != nil {
		writeError(w, r, sessionError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// signedIn reads the request's sign-in, writing the error if it has none.
func (h *authHandler) signedIn(w http.ResponseWriter, r *http.Request) (authn, bool) {
	a, ok := authnFrom(r.Context())
	if !ok || a.UserID == uuid.Nil {
		writeError(w, r, errUnauthenticated)
		return authn{}, false
	}
	return a, true
}

// requireSensitive wraps the handlers of sensitive routes (managing users,
// roles and their sessions, Show Document, the AI key; Show PIN and PUK needs
// only sim_cards.read since migration 0055): besides the route's permission,
// the password must have been entered recently (requireRecentSignIn). The
// permission is the user's grants now (A12-2b: access, every request, a
// token's too), so a demoted administrator is refused at the route at once.
func requireSensitive(tok *tokens, maxAge time.Duration) func(role.Permission, http.HandlerFunc) http.HandlerFunc {
	recent := requireRecentSignIn(tok, maxAge)
	return func(_ role.Permission, next http.HandlerFunc) http.HandlerFunc {
		return recent(next)
	}
}

// requireRecentSignIn wraps a handler that needs the password to have been
// entered within maxAge: at sign-in or confirmed since (reauth). Older, it is
// a 403 errRecentSignInRequired.
func requireRecentSignIn(tok *tokens, maxAge time.Duration) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			a, ok := authnFrom(r.Context())
			if !ok {
				writeError(w, r, errUnauthenticated)
				return
			}
			if at := a.AuthTime; at.IsZero() || tok.now().Sub(at) > maxAge {
				writeError(w, r, errRecentSignInRequired)
				return
			}
			next(w, r)
		}
	}
}
