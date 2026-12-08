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
	"github.com/remisb/foundation/kit"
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

// errSecondFactorRequired refuses a sign-in that needs a second factor from
// an app built before A12-5b, which cannot ask for the code (it sends no
// second_factor): 403. Once signed in in Workwear, it shares the sign-in.
var errSecondFactorRequired = apperr.New(apperr.Forbidden, "auth.second_factor_required", "Reload the app to sign in with your authenticator code, or sign in in Workwear first")

type authHandler struct {
	users    *user.Service
	identity *identity.Service
	metrics  *monitor.Metrics
	clock    kit.Clock
	cookies  cookiePolicy
	// session is the session token's cookie (authn.go, A11-3).
	session sessionCookie
}

// registerAuthRoutes mounts sign-in and the signed-in devices.
//
// A sign-in is a session of the foundation's identity module (A12-4b),
// which checks the password, keeps the session, limits failed attempts per
// email and writes the security log. The apps carry it in the HttpOnly
// session cookie (authn.go, A11-3), the only way a request signs in since
// the access token went (A12-4c). login and logout are public because the
// password or the cookie says who is asking. The refresh exchange (POST /auth/session) of
// browsers signed in before A11-3a went with A12-4b: it answers 401 and
// clears the refresh cookie, and such a browser signs in again.
//
// A role needing a second factor (role.SecondFactorPermissions, A12-5b)
// makes login answer what comes next instead of the user: the code from the
// authenticator app (POST /auth/totp), or setting one up (POST
// /auth/totp/enroll, then /auth/totp/confirm), in a sign-in that waits for it
// ten minutes and reaches nothing else. Those three are public, as login
// is: the waiting sign-in's cookie says who is asking, and they take no
// other.
//
// Two limits slow password guessing, at login and when the password is
// confirmed again (reauth). Every attempt counts against the client address
// (middleware.ClientAddr, resolved by the global ClientIP middleware), which
// stops one address spreading guesses across many accounts. Failed attempts
// also count against the email, in identity's security log, which stops
// many addresses guessing at one account, across restarts and instances
// (docs/specs/security-service.md).
func registerAuthRoutes(rt *router, svc services, clock kit.Clock, cfg config) {
	h := &authHandler{
		users: svc.users, identity: svc.identity, metrics: svc.metrics,
		clock: clock, cookies: newCookiePolicy(cfg), session: sessionCookie{secure: strings.HasPrefix(cfg.PublicBaseURL, "https://")},
	}
	limiter := middleware.RateLimiter(middleware.RateLimitConfig{
		RequestsPerInterval: cfg.LoginRateLimit,
		Interval:            cfg.LoginRateInterval,
		KeyFunc:             middleware.ClientAddr,
	})
	rt.public("POST /api/v1/auth/login", middleware.Chain(http.HandlerFunc(h.login), limiter))
	// The code steps have a budget of their own, four times login's: a first
	// setup alone takes three requests, and identity already ends a waiting
	// sign-in after five wrong codes and limits codes per user.
	codes := middleware.RateLimiter(middleware.RateLimitConfig{
		RequestsPerInterval: 4 * cfg.LoginRateLimit,
		Interval:            cfg.LoginRateInterval,
		KeyFunc:             middleware.ClientAddr,
	})
	rt.public("POST /api/v1/auth/totp", codes(http.HandlerFunc(h.verifyTOTP)))
	rt.public("POST /api/v1/auth/totp/enroll", codes(http.HandlerFunc(h.enrollTOTP)))
	rt.public("POST /api/v1/auth/totp/confirm", codes(http.HandlerFunc(h.confirmTOTP)))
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
	// SecondFactor says the app can ask for the second factor (A12-5b's
	// sign-in steps): without it, a sign-in that needs one is refused
	// (errSecondFactorRequired).
	SecondFactor bool `json:"second_factor"`
}

// loginResponse is login's and reauth's answer: the user, beside the session
// cookie set alongside.
type loginResponse struct {
	User user.User `json:"user"`
}

// nextResponse is login's answer when the sign-in waits for its second
// factor: identity.NextTOTP or identity.NextEnrollTOTP, the waiting
// sign-in's cookie set alongside.
type nextResponse struct {
	Next string `json:"next"`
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
	if err == nil && in.Next != identity.NextDone && !req.SecondFactor {
		// An app that cannot ask for the code: the waiting sign-in is ended
		// rather than left half done.
		err = h.identity.SignOut(r.Context(), in.Token)
		if err == nil {
			err = errSecondFactorRequired
		}
	}
	if err != nil {
		h.refused(w, r, err, user.ErrInvalidCredentials)
		return
	}
	h.cookies.clear(w) // a refresh cookie from before A11-3a counts for nothing now
	if in.Next != identity.NextDone {
		// The waiting sign-in's cookie ends with the browser, as the sign-in
		// itself does after identity's ten minutes.
		h.session.set(w, in.Token, identity.Session{}, h.clock.Now())
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, nextResponse{Next: in.Next})
		return
	}
	h.finish(w, r, in, nil)
}

// finish answers a finished sign-in: its cookie and the user, with the
// recovery codes when an authenticator was just set up.
func (h *authHandler) finish(w http.ResponseWriter, r *http.Request, in identity.SignedIn, codes []string) {
	u, err := h.users.Get(r.Context(), in.User.ID)
	if err != nil && codes != nil {
		// The authenticator is confirmed and its recovery codes stored:
		// they are shown whatever else failed, as they never are again. The
		// app reads who is signed in next.
		slog.WarnContext(r.Context(), "the user of a sign-in just finished could not be read", slog.Any("error", err))
		h.session.set(w, in.Token, in.Session, h.clock.Now())
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, confirmResponse{RecoveryCodes: codes})
		return
	}
	if err != nil {
		// No cookie is set: end the sign-in rather than leave it among the
		// user's devices.
		if serr := h.identity.SignOut(r.Context(), in.Token); serr != nil {
			slog.WarnContext(r.Context(), "a sign-in left live after a failed login", slog.Any("error", serr))
		}
		writeError(w, r, err)
		return
	}
	h.session.set(w, in.Token, in.Session, h.clock.Now())
	if codes != nil {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, confirmResponse{User: &u, RecoveryCodes: codes})
		return
	}
	writeSignedIn(w, u)
}

type totpRequest struct {
	// Code is the authenticator app's six digits.
	Code string `json:"code"`
	// RecoveryCode is one of the recovery codes, in place of Code.
	RecoveryCode string `json:"recovery_code"`
}

// pending is the request's cookie when it is a sign-in waiting for its
// second factor (identity's ErrMFAPending); anything else, a finished
// sign-in included, is a 401 written here. The code routes take nothing
// else: a signed-in person may not replace their authenticator here.
func (h *authHandler) pending(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !h.cookies.sameOrigin(r) {
		writeError(w, r, errCrossOrigin)
		return "", false
	}
	raw := h.session.value(r)
	_, err := h.identity.Resolve(r.Context(), raw)
	if errors.Is(err, identity.ErrMFAPending) {
		return raw, true
	}
	if err == nil || errors.Is(err, identity.ErrSessionNotFound) {
		err = errUnauthenticated
	}
	writeError(w, r, err)
	return "", false
}

// verifyTOTP finishes a waiting sign-in with the authenticator's code or a
// recovery code: a new cookie and the user.
func (h *authHandler) verifyTOTP(w http.ResponseWriter, r *http.Request) {
	raw, ok := h.pending(w, r)
	if !ok {
		return
	}
	var req totpRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	in, err := h.identity.VerifyTOTP(r.Context(), raw, req.Code, req.RecoveryCode)
	if err != nil {
		h.refused(w, r, err, errUnauthenticated)
		return
	}
	h.finish(w, r, in, nil)
}

// enrollResponse is a new authenticator to add: the QR code (SVG) and the
// otpauth address it carries, and the secret to type in by hand.
type enrollResponse struct {
	URI    string `json:"uri"`
	QRSVG  string `json:"qr_svg"`
	Secret string `json:"secret"`
}

// enrollTOTP starts setting up the authenticator app of a sign-in waiting
// for one (identity.NextEnrollTOTP); one already confirmed is
// identity.ErrStepUp's 403.
func (h *authHandler) enrollTOTP(w http.ResponseWriter, r *http.Request) {
	raw, ok := h.pending(w, r)
	if !ok {
		return
	}
	e, err := h.identity.EnrollTOTP(r.Context(), raw)
	if err != nil {
		h.refused(w, r, err, errUnauthenticated)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, enrollResponse{URI: e.URI, QRSVG: e.QRSVG, Secret: e.Secret})
}

type confirmRequest struct {
	Code string `json:"code"`
}

// confirmResponse is confirm's answer: the user (left out when it could not
// be read), and the recovery codes, shown once.
type confirmResponse struct {
	User          *user.User `json:"user,omitempty"`
	RecoveryCodes []string   `json:"recovery_codes"`
}

// confirmTOTP confirms the authenticator enrollTOTP started with a code from
// it, which finishes the waiting sign-in: a new cookie, the user and the
// recovery codes.
func (h *authHandler) confirmTOTP(w http.ResponseWriter, r *http.Request) {
	raw, ok := h.pending(w, r)
	if !ok {
		return
	}
	var req confirmRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := h.identity.ConfirmTOTP(r.Context(), raw, req.Code)
	if err == nil && c.SignedIn == nil {
		// Not a waiting sign-in after all: pending checked, so only a race.
		err = errUnauthenticated
	}
	if err != nil {
		h.refused(w, r, err, errUnauthenticated)
		return
	}
	h.finish(w, r, *c.SignedIn, c.RecoveryCodes)
}

// refused writes a refused sign-in, code or reauth, counting it by reason in
// the metrics: wrong is what a wrong password answers. A wrong code is
// identity's 400 naming the code.
func (h *authHandler) refused(w http.ResponseWriter, r *http.Request, err, wrong error) {
	var refusal *identity.Refusal
	switch {
	case errors.Is(err, identity.ErrWrongCode):
		h.metrics.SignInFailed(security.ReasonWrongCode)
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
// the user, what their roles allow now and the sign-in itself.
type sessionResponse struct {
	User        user.User `json:"user"`
	Permissions []string  `json:"permissions"`
	SessionID   string    `json:"session_id"`
	// AuthTime is when the password was last entered in this sign-in.
	AuthTime time.Time `json:"auth_time"`
	// SecondFactor: the user has an authenticator app (A12-5b), so Confirm
	// your password asks for its code.
	SecondFactor bool `json:"second_factor"`
	// RecoveryCodesLeft are their unused recovery codes, for Account
	// (A12-5c); left out without a second factor.
	RecoveryCodesLeft *int `json:"recovery_codes_left,omitempty"`
}

// currentSession is the request's sign-in, by its session cookie.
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
	var who identity.User
	if err == nil {
		_, who, err = h.identity.LiveSession(r.Context(), a.SessionID)
		if errors.Is(err, identity.ErrSessionNotFound) {
			err = errUnauthenticated
		}
	}
	var left *int
	if err == nil && who.MFA {
		// Only Account shows it: a failed count leaves it out, never the sign-in.
		if n, cerr := h.identity.RecoveryCodesLeft(r.Context(), a.principal()); cerr != nil {
			slog.WarnContext(r.Context(), "recovery codes left could not be counted", slog.Any("error", cerr))
		} else {
			left = &n
		}
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, sessionResponse{
		User: u, Permissions: role.Strings(a.Perms), SessionID: a.SessionID.String(), AuthTime: a.AuthTime.UTC(),
		SecondFactor: who.MFA, RecoveryCodesLeft: left,
	})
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
	// Code or RecoveryCode, in place of the password, confirms someone with a
	// second factor (A12-5b), whose password identity no longer takes here.
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

// reauth confirms the signed-in user in the session cookie's sign-in, which
// rotates its token and sets the cookie again, for actions that need a
// recent sign-in (requireRecentSignIn): by their password (identity's
// Reconfirm), or, for someone with an authenticator, by its code or a
// recovery code (identity's StepUp); their password alone is refused with
// identity's 403 auth.step_up_required, which the app answers by asking for
// the code. A wrong password or code is a 400 naming the field, not a 401,
// which would sign the app out.
func (h *authHandler) reauth(w http.ResponseWriter, r *http.Request) {
	a, ok := authnFrom(r.Context())
	if !ok {
		writeError(w, r, errUnauthenticated)
		return
	}
	raw := h.session.value(r)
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
	switch {
	case err != nil:
	case req.Code != "" || req.RecoveryCode != "":
		in, err = h.identity.StepUp(r.Context(), raw, req.Code, req.RecoveryCode)
	default:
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
	h.session.set(w, in.Token, in.Session, h.clock.Now())
	writeSignedIn(w, u)
}

// writeSignedIn answers login and reauth: the user, the session cookie
// already set. No token is answered since A12-4c.
func writeSignedIn(w http.ResponseWriter, u user.User) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, loginResponse{User: u})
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
func requireSensitive(clock kit.Clock, maxAge time.Duration) func(role.Permission, http.HandlerFunc) http.HandlerFunc {
	recent := requireRecentSignIn(clock, maxAge)
	return func(_ role.Permission, next http.HandlerFunc) http.HandlerFunc {
		return recent(next)
	}
}

// requireRecentSignIn wraps a handler that needs the password to have been
// entered within maxAge: at sign-in or confirmed since (reauth). Older, it is
// a 403 errRecentSignInRequired.
func requireRecentSignIn(clock kit.Clock, maxAge time.Duration) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			a, ok := authnFrom(r.Context())
			if !ok {
				writeError(w, r, errUnauthenticated)
				return
			}
			// An app token never passes: its user confirms their password in
			// the staff apps, never in a published app (A15-2).
			if at := a.AuthTime; a.byApp() || at.IsZero() || clock.Now().Sub(at) > maxAge {
				writeError(w, r, errRecentSignInRequired)
				return
			}
			next(w, r)
		}
	}
}
